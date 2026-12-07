// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"errors"
	"strconv"
	"strings"

	"github.com/kakala666/cago/internal/domain"
)

// NameCheck is what the new-machine wizard says of a name as it is typed.
// cagod checks it again when the Machine is created.
type NameCheck struct {
	// Name is the name the Machine gets, the one typed in lowercase; "" when
	// it is not valid.
	Name string `json:"name"`
	// Problem is why it is not valid, "" when it is: a reason of
	// domain.MachineNameReason, or NameTaken.
	Problem string `json:"problem,omitempty"`
	// Message says the Problem, in the UI's language.
	Message string `json:"message,omitempty"`
	// Suggestion is a valid name, not taken, made from the one typed, to use
	// instead; "" when it is valid, or nothing of it can be used.
	Suggestion string `json:"suggestion,omitempty"`
}

// NameTaken is the Problem of a name another Machine has.
const NameTaken = "taken"

// CheckName checks name as a new Machine's, with cagod's rules
// (domain.ParseMachineName); taken are the names of the Machines there are.
func (s *MachineService) CheckName(name string, taken []string) NameCheck {
	used := make(map[string]bool, len(taken))
	for _, t := range taken {
		used[strings.ToLower(t)] = true
	}
	problem := nameProblem(name, used)
	if problem == "" {
		return NameCheck{Name: strings.ToLower(name)}
	}
	out := NameCheck{Problem: problem, Suggestion: suggestName(name, used)}
	switch problem {
	case NameTaken:
		out.Message = s.b.printer().T("error.already-exists", strings.ToLower(name))
	case string(domain.MachineNameReserved):
		out.Message = s.b.printer().T("error.reserved", strings.ToLower(name))
	default:
		out.Message = s.b.printer().T("name." + problem)
	}
	return out
}

// nameProblem is the first problem ParseMachineName finds with name, or
// NameTaken; "" when there is none.
func nameProblem(name string, used map[string]bool) string {
	n, err := domain.ParseMachineName(name)
	if e, ok := errors.AsType[*domain.MachineNameError](err); ok {
		return string(e.Reason)
	}
	if used[n.String()] {
		return NameTaken
	}
	return ""
}

// suggestName fixes name's problems one at a time, as ParseMachineName
// reports only the first, until none is left; "" when nothing of it is
// usable.
func suggestName(name string, used map[string]bool) string {
	// Each fix removes a problem for good; a few rounds fix them all.
	for range 8 {
		switch nameProblem(name, used) {
		case "":
			return strings.ToLower(name)
		case string(domain.MachineNameEmpty):
			return ""
		case string(domain.MachineNameInvalidChar):
			name = replaceInvalid(name)
		case string(domain.MachineNameMustStartWithLetter):
			name = strings.TrimLeft(name, "-")
			if name != "" && !isASCIILetter(name[0]) {
				name = "m-" + name
			}
		case string(domain.MachineNameEndsWithHyphen):
			name = strings.TrimRight(name, "-")
		case string(domain.MachineNameTooLong):
			name = name[:domain.MaxMachineNameLength]
		case string(domain.MachineNameReserved):
			return withSuffix(strings.ToLower(name), 1, used)
		case NameTaken:
			return withSuffix(strings.ToLower(name), 2, used)
		}
	}
	return ""
}

// replaceInvalid replaces each run of characters a name cannot have with
// one '-'.
func replaceInvalid(name string) string {
	var b strings.Builder
	hyphen := false
	for _, r := range name {
		ok := r < 0x80 && (isASCIILetter(byte(r)) || '0' <= r && r <= '9' || r == '-')
		switch {
		case ok:
			b.WriteRune(r)
			hyphen = r == '-'
		case !hyphen:
			b.WriteByte('-')
			hyphen = true
		}
	}
	return b.String()
}

// withSuffix is name with the first "-<n>", from n = from, that makes a
// valid name not taken, shortening name to fit.
func withSuffix(name string, from int, used map[string]bool) string {
	for n := from; ; n++ {
		suffix := "-" + strconv.Itoa(n)
		base := name[:min(len(name), domain.MaxMachineNameLength-len(suffix))]
		if c := strings.TrimRight(base, "-") + suffix; nameProblem(c, used) == "" {
			return c
		}
	}
}

func isASCIILetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
