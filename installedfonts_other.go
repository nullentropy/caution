//go:build !darwin

package caution

func installedFaces() ([]installedFace, error) { return nil, errNoInstalledFonts }
