package common

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

const (
	webmHeader  = 0x1A45DFA3
	webmSegment = 0x18538067
	webmInfo    = 0x1549A966
	webmTracks  = 0x1654AE6B
	webmCluster = 0x1F43B675
)

type webmElement struct {
	id               uint64
	start, data, end int64
	unknown          bool
}

type webmReader struct {
	io.ReadSeeker
	buf [8]byte
}

func (reader *webmReader) vint(limit int64, id bool) (uint64, int, error) {
	if limit < 1 {
		return 0, 0, io.ErrUnexpectedEOF
	}
	if _, err := io.ReadFull(reader, reader.buf[:1]); err != nil {
		return 0, 0, err
	}
	marker := byte(0x80)
	width := 1
	for marker != 0 && reader.buf[0]&marker == 0 {
		marker >>= 1
		width++
	}
	if marker == 0 || id && width > 4 || int64(width) > limit {
		return 0, 0, fmt.Errorf("invalid WebM variable-length integer")
	}
	if _, err := io.ReadFull(reader, reader.buf[1:width]); err != nil {
		return 0, 0, err
	}
	value := uint64(reader.buf[0])
	if !id {
		value &= uint64(marker - 1)
	}
	for _, part := range reader.buf[1:width] {
		value = value<<8 | uint64(part)
	}
	return value, width, nil
}

func (reader *webmReader) element(start, limit int64) (webmElement, error) {
	if _, err := reader.Seek(start, io.SeekStart); err != nil {
		return webmElement{}, err
	}
	id, idWidth, err := reader.vint(limit-start, true)
	if err != nil {
		return webmElement{}, err
	}
	size, sizeWidth, err := reader.vint(limit-start-int64(idWidth), false)
	if err != nil {
		return webmElement{}, err
	}
	data := start + int64(idWidth+sizeWidth)
	unknown := size == (uint64(1)<<(7*sizeWidth))-1
	if unknown && (id == webmSegment || id == webmCluster) {
		return webmElement{id, start, data, limit, true}, nil
	}
	if unknown || size > uint64(limit-data) {
		return webmElement{}, fmt.Errorf("invalid WebM element size for %#x", id)
	}
	return webmElement{id, start, data, data + int64(size), false}, nil
}

func (reader *webmReader) scalar(element webmElement) (uint64, error) {
	size := element.end - element.data
	if size > int64(len(reader.buf)) {
		return 0, fmt.Errorf("invalid WebM scalar size")
	}
	clear(reader.buf[:])
	_, err := io.ReadFull(reader, reader.buf[8-size:])
	return binary.BigEndian.Uint64(reader.buf[:]), err
}

func (reader *webmReader) info(element webmElement) (float64, float64, error) {
	scale, duration := float64(1_000_000), 0.0
	for pos := element.data; pos < element.end; {
		child, err := reader.element(pos, element.end)
		if err != nil {
			return 0, 0, err
		}
		pos = child.end
		switch child.id {
		case 0x2AD7B1:
			value, err := reader.scalar(child)
			if err != nil || value == 0 {
				return 0, 0, fmt.Errorf("invalid WebM TimestampScale")
			}
			scale = float64(value)
		case 0x4489:
			value, err := reader.scalar(child)
			if err != nil {
				return 0, 0, err
			}
			switch child.end - child.data {
			case 4:
				duration = float64(math.Float32frombits(uint32(value)))
			case 8:
				duration = math.Float64frombits(value)
			default:
				return 0, 0, fmt.Errorf("invalid WebM Duration size")
			}
		}
	}
	seconds := duration * (scale / 1e9)
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return 0, 0, fmt.Errorf("invalid WebM Duration")
	}
	return scale, seconds, nil
}

type webmAudioTrack struct {
	opus            bool
	defaultDuration float64
	codecDelay      float64
}

func (reader *webmReader) audioTracks(element webmElement, tracks map[uint64]webmAudioTrack) error {
	for pos := element.data; pos < element.end; {
		entry, err := reader.element(pos, element.end)
		if err != nil {
			return err
		}
		pos = entry.end
		if entry.id != 0xAE {
			continue
		}
		var number, trackType uint64
		var track webmAudioTrack
		for fieldPos := entry.data; fieldPos < entry.end; {
			field, err := reader.element(fieldPos, entry.end)
			if err != nil {
				return err
			}
			fieldPos = field.end
			switch field.id {
			case 0xD7, 0x83, 0x23E383, 0x56AA:
				value, err := reader.scalar(field)
				if err != nil {
					return err
				}
				switch field.id {
				case 0xD7:
					number = value
				case 0x83:
					trackType = value
				case 0x23E383:
					track.defaultDuration = float64(value)
				case 0x56AA:
					track.codecDelay = float64(value)
				}
			case 0x86:
				if field.end-field.data == 6 {
					if _, err := io.ReadFull(reader, reader.buf[:6]); err != nil {
						return err
					}
					track.opus = string(reader.buf[:6]) == "A_OPUS"
				}
			}
		}
		if number != 0 && trackType == 2 {
			tracks[number] = track
		}
	}
	return nil
}

func (reader *webmReader) audioBlockEnd(block webmElement, tracks map[uint64]webmAudioTrack, timestamp, scale, duration, padding float64) (float64, error) {
	if _, err := reader.Seek(block.data, io.SeekStart); err != nil {
		return 0, err
	}
	size := block.end - block.data
	number, width, err := reader.vint(size, false)
	if err != nil || size-int64(width) < 3 {
		return 0, fmt.Errorf("invalid WebM block header")
	}
	track, ok := tracks[number]
	if !ok {
		return 0, nil
	}
	if _, err := io.ReadFull(reader, reader.buf[:3]); err != nil {
		return 0, err
	}
	offset := int16(binary.BigEndian.Uint16(reader.buf[:2]))
	lacing := (reader.buf[2] >> 1) & 3
	remaining := size - int64(width) - 3
	if duration == 0 && track.opus {
		duration, err = reader.opusBlockDuration(block.end-remaining, block.end, lacing)
		if err != nil {
			return 0, err
		}
	} else if duration == 0 && lacing != 0 && track.defaultDuration > 0 && remaining > 0 {
		if _, err := io.ReadFull(reader, reader.buf[:1]); err != nil {
			return 0, err
		}
		duration = float64(int(reader.buf[0])+1) * track.defaultDuration
	} else if duration == 0 && lacing == 0 {
		duration = track.defaultDuration
	}
	if duration <= 0 {
		return 0, fmt.Errorf("WebM audio block has no supported duration")
	}
	return (timestamp+float64(offset))*scale + duration - track.codecDelay - padding, nil
}

func (reader *webmReader) opusBlockDuration(pos, end int64, lacing byte) (float64, error) {
	var sizes [256]int64
	packetCount := 1
	invalidLacing := fmt.Errorf("invalid WebM Opus lacing")
	if lacing != 0 {
		if pos == end {
			return 0, invalidLacing
		}
		if _, err := io.ReadFull(reader, reader.buf[:1]); err != nil {
			return 0, err
		}
		packetCount = int(reader.buf[0]) + 1
		pos++
		if packetCount < 2 {
			return 0, invalidLacing
		}
	}
	var totalSize int64
	for index := 0; index < packetCount-1; index++ {
		var packetSize int64
		switch lacing {
		case 1:
			for {
				if pos >= end {
					return 0, invalidLacing
				}
				if _, err := io.ReadFull(reader, reader.buf[:1]); err != nil {
					return 0, err
				}
				pos++
				packetSize += int64(reader.buf[0])
				if packetSize > end-pos-totalSize {
					return 0, invalidLacing
				}
				if reader.buf[0] != 255 {
					break
				}
			}
		case 2:
			if (end-pos)%int64(packetCount) != 0 {
				return 0, invalidLacing
			}
			packetSize = (end - pos) / int64(packetCount)
		case 3:
			value, width, err := reader.vint(end-pos, false)
			if err != nil {
				return 0, err
			}
			pos += int64(width)
			packetSize = int64(value)
			if index > 0 {
				packetSize += sizes[index-1] - (1<<(7*width-1) - 1)
			}
		}
		if packetSize <= 0 || packetSize > end-pos-totalSize {
			return 0, invalidLacing
		}
		sizes[index] = packetSize
		totalSize += packetSize
	}
	sizes[packetCount-1] = end - pos - totalSize
	var duration float64
	for index, packetSize := range sizes[:packetCount] {
		if packetSize <= 0 {
			return 0, invalidLacing
		}
		if index > 0 {
			if _, err := reader.Seek(pos, io.SeekStart); err != nil {
				return 0, err
			}
		}
		pos += packetSize
		if _, err := io.ReadFull(reader, reader.buf[:1]); err != nil {
			return 0, err
		}
		toc := reader.buf[0]
		config := toc >> 3
		frameMs := 0.0
		switch {
		case config < 12:
			frameMs = [...]float64{10, 20, 40, 60}[config%4]
		case config < 16:
			frameMs = [...]float64{10, 20}[config%2]
		default:
			frameMs = [...]float64{2.5, 5, 10, 20}[config%4]
		}
		frames := 1
		switch toc & 3 {
		case 1, 2:
			frames = 2
		case 3:
			if packetSize < 2 {
				return 0, fmt.Errorf("truncated WebM Opus packet")
			}
			if _, err := io.ReadFull(reader, reader.buf[:1]); err != nil {
				return 0, err
			}
			frames = int(reader.buf[0] & 0x3f)
		}
		packetMs := float64(frames) * frameMs
		if packetMs <= 0 || packetMs > 120 {
			return 0, fmt.Errorf("invalid WebM Opus packet duration")
		}
		duration += packetMs * 1e6
	}
	return duration, nil
}

func (reader *webmReader) clusterEnd(cluster webmElement, tracks map[uint64]webmAudioTrack, scale float64) (int64, float64, error) {
	var timestamp, latest float64
	for pos := cluster.data; pos < cluster.end; {
		child, err := reader.element(pos, cluster.end)
		if err != nil {
			return 0, 0, err
		}
		if cluster.unknown {
			switch child.id {
			case webmCluster, webmInfo, webmTracks, 0x114D9B74, 0x1C53BB6B, 0x1941A469, 0x1043A770, 0x1254C367:
				return child.start, latest, nil
			}
		}
		pos = child.end
		var end float64
		switch child.id {
		case 0xE7:
			value, err := reader.scalar(child)
			if err != nil {
				return 0, 0, err
			}
			timestamp = float64(value)
		case 0xA3:
			end, err = reader.audioBlockEnd(child, tracks, timestamp, scale, 0, 0)
		case 0xA0:
			var block webmElement
			var duration, padding float64
			for groupPos := child.data; groupPos < child.end; {
				field, err := reader.element(groupPos, child.end)
				if err != nil {
					return 0, 0, err
				}
				groupPos = field.end
				switch field.id {
				case 0xA1:
					block = field
				case 0x9B, 0x75A2:
					value, err := reader.scalar(field)
					if err != nil {
						return 0, 0, err
					}
					if field.id == 0x9B {
						duration = float64(value) * scale
					} else if size := field.end - field.data; size > 0 && value>>(size*8-1) == 0 {
						padding = float64(value)
					}
				}
			}
			if block.id != 0 {
				end, err = reader.audioBlockEnd(block, tracks, timestamp, scale, duration, padding)
			}
		}
		if err != nil {
			return 0, 0, err
		}
		latest = max(latest, end)
	}
	return cluster.end, latest, nil
}

func getWebMDuration(source io.ReadSeeker) (float64, error) {
	reader := webmReader{ReadSeeker: source}
	fileEnd, err := reader.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	header, err := reader.element(0, fileEnd)
	if err != nil || header.id != webmHeader {
		return 0, fmt.Errorf("invalid WebM header")
	}
	for pos := header.end; pos < fileEnd; {
		segment, err := reader.element(pos, fileEnd)
		if err != nil {
			return 0, err
		}
		pos = segment.end
		if segment.id != webmSegment {
			continue
		}
		scale, latest := float64(1_000_000), 0.0
		tracks := make(map[uint64]webmAudioTrack)
		for childPos := segment.data; childPos < segment.end; {
			child, err := reader.element(childPos, segment.end)
			if err != nil {
				return 0, err
			}
			childPos = child.end
			switch child.id {
			case webmInfo:
				var seconds float64
				scale, seconds, err = reader.info(child)
				if err != nil || seconds > 0 {
					return seconds, err
				}
			case webmTracks:
				if err := reader.audioTracks(child, tracks); err != nil {
					return 0, err
				}
			case webmCluster:
				var end float64
				childPos, end, err = reader.clusterEnd(child, tracks, scale)
				if err != nil {
					return 0, err
				}
				latest = max(latest, end)
			}
		}
		if latest > 0 {
			return latest / 1e9, nil
		}
		break
	}
	return 0, fmt.Errorf("WebM audio duration not found")
}
