package main

type LoadedLib struct {
	Name     string
	Dir      string
	MainFile string
	Code     string
	Manifest LibManifest
}
