package prompt

import (
	"os"
	"strings"
)

func Read(value string) (string, error) {
	if strings.HasPrefix(value, "@") {
		data, err := os.ReadFile(strings.TrimPrefix(value, "@"))
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	return value, nil
}
