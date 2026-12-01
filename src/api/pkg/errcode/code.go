// Package errcode defines business errors shared by API and Web clients.
package errcode

import "strconv"

//go:generate python3 generate.py
type Code int

func (c Code) Error() string { return "business error " + strconv.Itoa(int(c)) }
