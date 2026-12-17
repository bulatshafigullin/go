// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package load

import (
	"bytes"
	"go/scanner"
	"go/token"
)

// soppoTestSource projects a .sop test file onto the Go syntax needed for test
// discovery. Package and import clauses, test signatures, and comments are
// preserved at their original offsets. The compiler, not this projection,
// checks the original file, including its initializers and function bodies.
func soppoTestSource(filename string, src []byte) []byte {
	out := bytes.Clone(src)
	file := token.NewFileSet().AddFile(filename, -1, len(src))
	var scan scanner.Scanner
	// Soppo punctuation can be illegal to the Go scanner, but it doesn't
	// change the token boundaries of comments, literals, or delimiters.
	scan.Init(file, src, nil, scanner.ScanComments)

	depth := 0
	atDeclStart := true
	funcStart := -1 // offset of a top-level func awaiting its name
	var keep, testFunc, inBody, bodySeparator, inAttribute bool
	var prev token.Token
	blankFrom := -1
	var insertSemi bool
	for {
		pos, tok, lit := scan.Scan()
		off := file.Offset(pos)
		if blankFrom >= 0 {
			// Blank through the next token's start, preserving line breaks
			// and byte offsets. This works with the bootstrap Go scanner,
			// which does not report token end positions.
			for i := blankFrom; i < off; i++ {
				if out[i] != '\n' && out[i] != '\r' {
					out[i] = ' '
				}
			}
			if insertSemi {
				out[blankFrom] = ';'
			}
			blankFrom = -1
		}
		if tok == token.EOF {
			return out
		}
		if tok == token.COMMENT {
			bodySeparator = false
			continue
		}

		if atDeclStart {
			inAttribute = tok == token.LBRACK
			keep = tok == token.PACKAGE || tok == token.IMPORT
			testFunc = false
			if tok == token.FUNC {
				funcStart = off
			}
			atDeclStart = false
		} else if funcStart >= 0 {
			if tok == token.IDENT && (isTest(lit, "Test") || isTest(lit, "Benchmark") || isTest(lit, "Fuzz") || isTest(lit, "Example")) {
				copy(out[funcStart:], "func")
				keep, testFunc = true, true
			}
			funcStart = -1
		}

		// Preserve the outer braces of test bodies. At depth zero, a
		// brace following struct or interface belongs to a result type.
		bodyToken := inBody && !(tok == token.RBRACE && depth == 1)
		switch tok {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			if depth == 0 && testFunc && tok == token.LBRACE && prev != token.STRUCT && prev != token.INTERFACE {
				inBody, bodySeparator = true, false
			}
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			if depth > 0 {
				depth--
			}
			if depth == 0 {
				inBody = false
				if inAttribute && tok == token.RBRACK {
					inAttribute, atDeclStart = false, true
				}
			}
		case token.SEMICOLON:
			atDeclStart = depth == 0
		}

		if (!keep || bodyToken) && !(tok == token.SEMICOLON && lit == "\n") {
			blankFrom = off
			// Keep consecutive comments separated if there was code between
			// them. go/doc uses the last comment group for example output.
			insertSemi = bodyToken && !bodySeparator
			bodySeparator = bodySeparator || bodyToken
		}
		prev = tok
	}
}
