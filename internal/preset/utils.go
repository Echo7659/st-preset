package preset

import (
	"strconv"
	"strings"
	"unicode"

	"stpreset/internal/domain"
)

const containsAllSeparator = "\x00"

func stringInt(value int) string {
	return strconv.Itoa(value)
}

func containsFold(value string, part string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(part))
}

func joinContainsAll(values []string) string {
	return strings.Join(values, containsAllSeparator)
}

func splitContainsAll(value string) []string {
	return strings.Split(value, containsAllSeparator)
}

func enabledMap(document domain.PresetDocument) map[string]bool {
	result := map[string]bool{}
	for _, group := range document.PromptOrder {
		for _, item := range group.Order {
			result[item.Identifier] = item.Enabled
		}
	}
	return result
}

func tgRegexVersion(document domain.PresetDocument) string {
	for _, script := range RegexScripts(document) {
		if strings.Contains(script.ScriptName, "V1.1.3") {
			return "V1.1.3"
		}
	}
	return "不匹配"
}

func isNameBoundary(value rune) bool {
	return !(unicode.IsLetter(value) || unicode.IsDigit(value) || value == '_')
}
