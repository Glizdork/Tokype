package main

type LibManifest struct {
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	Type     string   `json:"type"`
	Main     string   `json:"main"`
	Files    []string `json:"files"`
	URL      string   `json:"url"`
	FullName string   `json:"full_name"`
	Hash     string   `json:"hash"`
}
