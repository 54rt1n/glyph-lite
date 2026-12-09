// Package commandmeta holds command metadata shared by gl and optional utilities.
package commandmeta

var CoreFlags = map[string]string{
	"init": "", "export": "", "import": "", "etch": "summary s type t star tag ref graph", "amend": "summary s type t star unstar tag ref append revision", "show": "facet", "list": "facet tag type t star since until today limit", "ask": "facet tag type t since until today limit", "context": "tag budget verbose v", "link": "as remove", "related": "facet depth direction limit", "forget": "revision", "restore": "revision", "purge": "revision", "deleted": "", "reindex": "force", "skill": "markdown", "doctor": "repair",
}

var OntologyFlags = map[string]string{
	"overview": "limit offset connections view tag untagged all-tags", "show": "limit offset connections",
	"inventory": "limit after body", "export": "", "validate": "review", "apply": "review", "sources": "", "articles": "limit offset",
}
