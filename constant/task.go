package constant

type TaskPlatform string

const (
	TaskPlatformSuno       TaskPlatform = "suno"
	TaskPlatformMiniMaxV2  TaskPlatform = "minimax-v2"
	TaskPlatformMMseqs     TaskPlatform = "mmseqs"
	TaskPlatformMidjourney              = "mj"
)

const MMseqsSubmitPath = "/ticket/msa"
const MMseqsPairPath = "/ticket/pair"

func IsMMseqsSubmitPath(path string) bool {
	return path == MMseqsSubmitPath || path == MMseqsPairPath
}

const (
	SunoActionMusic  = "MUSIC"
	SunoActionLyrics = "LYRICS"

	TaskActionGenerate          = "generate"
	TaskActionTextGenerate      = "textGenerate"
	TaskActionFirstTailGenerate = "firstTailGenerate"
	TaskActionReferenceGenerate = "referenceGenerate"
	TaskActionRemix             = "remixGenerate"
)

var SunoModel2Action = map[string]string{
	"suno_music":  SunoActionMusic,
	"suno_lyrics": SunoActionLyrics,
}
