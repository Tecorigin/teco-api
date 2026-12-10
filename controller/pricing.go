package controller

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

func filterPricingByUsableGroups(pricing []model.Pricing, usableGroup map[string]string) []model.Pricing {
	if len(pricing) == 0 {
		return pricing
	}
	if len(usableGroup) == 0 {
		return []model.Pricing{}
	}

	filtered := make([]model.Pricing, 0, len(pricing))
	for _, item := range pricing {
		if common.StringsContains(item.EnableGroup, "all") {
			filtered = append(filtered, item)
			continue
		}
		for _, group := range item.EnableGroup {
			if _, ok := usableGroup[group]; ok {
				filtered = append(filtered, item)
				break
			}
		}
	}
	return filtered
}

func GetPricingRateLimits(c *gin.Context) {
	modelName := strings.TrimSpace(c.Query("model"))
	if modelName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Model name is required"})
		return
	}
	user, err := model.GetUserCache(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pricing := filterPricingByUsableGroups(model.GetPricing(), service.GetUserUsableGroups(user.Group))
	available := false
	for _, entry := range pricing {
		if entry.ModelName == modelName && entry.ShowActualRateLimits {
			available = true
			break
		}
	}
	if !available {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Model not found"})
		return
	}
	limit, err := model.GetEffectiveUserRateLimit(user.Id, user.Group, modelName)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var rpm, tpm int64
	if limit != nil {
		rpm, tpm = limit.RPM, limit.TPM
	}
	common.ApiSuccess(c, gin.H{"rpm": rpm, "tpm": tpm})
}

func GetPricing(c *gin.Context) {
	pricing := model.GetPricing()
	userID := c.GetInt("id")
	groupRatio := ratio_setting.GetGroupRatioCopy()
	var group string
	var showAllGroups bool
	if userID > 0 {
		user, err := model.GetUserCache(userID)
		if err == nil {
			group = user.Group
			showAllGroups = user.Status == common.UserStatusEnabled &&
				(user.Role == common.RoleAdminUser || user.Role == common.RoleRootUser)
			for g := range groupRatio {
				ratio, ok := ratio_setting.GetGroupGroupRatio(group, g)
				if ok {
					groupRatio[g] = ratio
				}
			}
		}
	}

	usableGroup := service.GetUserUsableGroups(group)
	if showAllGroups {
		for _, item := range pricing {
			for _, modelGroup := range item.EnableGroup {
				if modelGroup == "all" {
					continue
				}
				if _, ok := usableGroup[modelGroup]; !ok {
					usableGroup[modelGroup] = modelGroup
				}
			}
		}
	} else {
		pricing = filterPricingByUsableGroups(pricing, usableGroup)
		for modelGroup := range groupRatio {
			if _, ok := usableGroup[modelGroup]; !ok {
				delete(groupRatio, modelGroup)
			}
		}
	}

	c.JSON(200, gin.H{
		"success":            true,
		"data":               pricing,
		"vendors":            model.GetVendors(),
		"group_ratio":        groupRatio,
		"usable_group":       usableGroup,
		"supported_endpoint": model.GetSupportedEndpointMap(),
		"auto_groups":        service.GetUserAutoGroup(group),
		"pricing_version":    "a42d372ccf0b5dd13ecf71203521f9d2",
	})
}

func ResetModelRatio(c *gin.Context) {
	defaultStr := ratio_setting.DefaultModelRatio2JSONString()
	err := model.UpdateOption("ModelRatio", defaultStr)
	if err != nil {
		c.JSON(200, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	err = ratio_setting.UpdateModelRatioByJSONString(defaultStr)
	if err != nil {
		c.JSON(200, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "重置模型倍率成功",
	})
}
