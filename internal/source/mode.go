package source

import "fmt"

// FileMode is a Git entry mode. Raw diffs use 000000 for an absent side; an absent Blob is zero.
type FileMode string

const (
	modeNone       FileMode = "000000"
	modeTree       FileMode = "040000"
	modeRegular    FileMode = "100644"
	modeExecutable FileMode = "100755"
	modeSymlink    FileMode = "120000"
	modeSubmodule  FileMode = "160000"
)

// kindBlob is Git's name for the type of an object that holds a file's content.
const kindBlob = "blob"

func (m FileMode) regular() bool { return m == modeRegular || m == modeExecutable }

func (m FileMode) blob() bool { return m.regular() || m == modeSymlink }

func treeMode(text, kind string) (FileMode, error) {
	mode := FileMode(text)
	switch {
	case mode.blob() && kind == kindBlob, mode == modeTree && kind == "tree", mode == modeSubmodule && kind == "commit":
		return mode, nil
	default:
		return "", fmt.Errorf("ls-tree: invalid mode and object type %.16q %.16q", text, kind)
	}
}
