package editor

// ImageRefSource identifies one document or knowledge card occurrence referencing an image.
type ImageRefSource struct {
	Title     string
	Subtext   string
	IsCard    bool
	IsCurrent bool
	Count     int
}

// ImageRefInfo holds capabilities and, after a fresh check, reference details.
type ImageRefInfo struct {
	Draft               bool // Apply to the active card draft without publishing an asset.
	Local               bool
	InSpace             bool
	CanOverwriteAll     bool
	CanOverwriteCurrent bool
	RefCount            int
	Refs                []ImageRefSource
	NonNativeFormat     bool
}
