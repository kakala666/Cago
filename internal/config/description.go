// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import "github.com/kakala666/cago/internal/domain"

var errDescription = &ProblemError{
	Reason: "description", msg: `write a description as one text, or as "{en: ..., zh: ...}" with en required`,
}

// parseDescription reads "text", kept as English, or "{en: text, zh: text}".
func parseDescription(v any) (domain.Description, error) {
	switch d := v.(type) {
	case nil:
		return domain.Description{}, nil
	case string:
		return domain.Description{English: d}, nil
	case map[string]any:
		var out domain.Description
		for key, text := range d {
			s, ok := text.(string)
			if !ok {
				return domain.Description{}, errDescription
			}
			switch key {
			case "en":
				out.English = s
			case "zh":
				out.Chinese = s
			default:
				return domain.Description{}, errDescription
			}
		}
		if out.English == "" {
			return domain.Description{}, errDescription
		}
		return out, nil
	}
	return domain.Description{}, errDescription
}

// formatDescription writes one text when there is no Chinese, else both.
func formatDescription(d domain.Description) any {
	switch {
	case d.Chinese != "":
		return map[string]string{"en": d.English, "zh": d.Chinese}
	case d.English != "":
		return d.English
	}
	return nil
}
