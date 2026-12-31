package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// exportsDir is the shared folder where exported chats are stored.
func exportsDir() string {
	base, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "exports")
}

// writeExport saves one chat transcript as a text file and returns its path.
func writeExport(title, content string) (string, error) {
	if len(strings.TrimSpace(content)) == 0 {
		return "", errors.New("tidak ada pesan untuk diekspor")
	}
	if len(content) > 2<<20 {
		return "", errors.New("ekspor terlalu besar")
	}
	dir := exportsDir()
	if dir == "" {
		return "", errors.New("folder data aplikasi tidak tersedia")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := chatFolder(title)
	if name == "" {
		name = "chat"
	}
	// ponytail: millisecond suffix keeps parallel bulk exports apart; switch
	// to a counter file inside the folder if collisions ever matter.
	path := filepath.Join(dir, name+"-"+time.Now().Format("20060102-150405.000")+".txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
