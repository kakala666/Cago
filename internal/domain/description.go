// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

// Description says what a Tool or a Template is. Built-in ones have it in
// English and in Chinese; a user's file may have just one text, whatever its
// language, which is kept as English and shown when there is no Chinese.
type Description struct {
	English string
	Chinese string // empty when there is none
}
