package model

// Release is a published set of images, all made of the tree as one commit had it
type Release struct {
	Tag    string   `json:"tag"`
	URL    string   `json:"url"` // its page
	Commit string   `json:"commit"`
	Images []*Image `json:"images"`
}

// Image is one medium of a release
type Image struct {
	Name     string    `json:"name"`
	URL      string    `json:"url"` // where it is downloaded
	Sha256   string    `json:"sha256"`
	Facts    []Fact    `json:"facts"`
	Packages []Shipped `json:"packages"`
}

// Shipped is a package an image carries
type Shipped struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Archive   string `json:"archive"`
	Port      string `json:"port"`      // the key of its port, as Port.Key has it
	Installed bool   `json:"installed"` // in the system of the image, not only on its medium
	Target    string `json:"target"`    // what it was built for, as the matrix names it, "" when the release does not say
	// the folder of the recipe and its files, as the commit of the release had them
	Recipe string   `json:"recipe"`
	Files  []Source `json:"files"`
}

// Source is one file of a recipe at the commit of a release
type Source struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}
