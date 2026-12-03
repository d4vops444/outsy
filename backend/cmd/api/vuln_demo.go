package main

import "golang.org/x/text/language"

// THROWAWAY: proves the govulncheck job fails. Never merge.
var _, _, _ = language.ParseAcceptLanguage("en")
