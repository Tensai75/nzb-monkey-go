package main

import (
	"archive/zip"
	"compress/flate"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/nilsocket/svach"
	"github.com/skratchdot/open-golang/open"
)

// function to save the nzb file
func execute_push(nzb string) error {

	fmt.Println()
	Log.Info("Saving the NZB file ...")

	category := checkCategories("EXECUTE", "")

	var basepath string
	var path string
	var err error

	if filepath.IsAbs(conf.Execute.Nzbsavepath) {
		basepath = conf.Execute.Nzbsavepath
	} else {
		basepath = filepath.Join(homePath, conf.Execute.Nzbsavepath)
	}

	if conf.Execute.Category_folder && category != "" {
		if !filepath.IsLocal(category) {
			return fmt.Errorf("invalid category folder %q: path must be relative to the save directory", category)
		}
		path = filepath.Join(basepath, category)
	} else {
		path = basepath
	}

	if path, err = filepath.Abs(path); err != nil {
		return err
	}

	if err := ensureDirectory(path); err != nil {
		return fmt.Errorf("unable to save NZB file: %w", err)
	}

	// clean up files before writing new one
	if conf.Execute.CleanUpEnable {
		execute_cleanup(basepath)
	}

	// sanitize filename
	sanitize, _ := svach.WithOpts("", 255)
	nzbFileName := sanitize.Name(args.Title)

	// make filenames
	zipFileName := nzbFileName
	if conf.Execute.Passtofile && args.Password != "" {
		// check if password contains invalid characters for file names
		password := sanitize.Name(args.Password)
		if password != args.Password {
			Log.Warn("The password contains invalid characters for file names")
		} else {
			nzbFileName += fmt.Sprintf("{{%s}}", args.Password)
		}
	}

	// write file
	if path, err = writeFile(path, nzbFileName, nzb, conf.Execute.SaveAsZip, zipFileName); err != nil {
		return err
	} else {
		Log.Succ("The NZB file was saved as '%s'", path)
	}

	// copy password to clipboard
	if conf.Execute.Passtoclipboard {
		fmt.Println()
		Log.Info("Copying password to clipboard ...")
		if err := clipboard.WriteAll(args.Password); err != nil {
			Log.Warn("Unable to copy password to clipboard: %s", err.Error())
		}
	}

	// execute default program
	if !conf.Execute.Dontexecute {
		fmt.Println()
		Log.Info("Executing default program for NZB files ...")
		if err := open.Run(path); err != nil {
			Log.Warn("Unable to execute default program: %s", err.Error())
		}
	}

	return nil

}

func ensureDirectory(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("path '%s' exists but is not a directory", path)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("unable to access path '%s': %w", path, err)
	}

	Log.Warn("Path '%s' does not exist", path)
	Log.Info("Creating path '%s' ...", path)
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("error creating path '%s': %w", path, err)
	}
	return nil
}

func writeFile(path string, fileName string, file string, compress bool, zipFileName string) (string, error) {
	if compress {
		path = filepath.Join(path, zipFileName+".zip")
		archive, err := os.Create(path)
		if err != nil {
			return "", err
		}
		defer archive.Close()
		zipWriter := zip.NewWriter(archive)
		defer zipWriter.Close()
		zipWriter.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
			return flate.NewWriter(out, flate.BestCompression)
		})
		zippedFile, err := zipWriter.Create(fileName + ".nzb")
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(zippedFile, strings.NewReader(file)); err != nil {
			return "", err
		}
	} else {
		path = filepath.Join(path, fileName+".nzb")
		if err := os.WriteFile(path, []byte(file), 0644); err != nil {
			return "", err
		}
	}
	return path, nil
}

func execute_cleanup(path string) {
	Log.Info("Cleaning up nzb folder '%s'", path)
	if files, err := os.ReadDir(path); err == nil {
		delete_files(files, path, 0)
	}
}

func delete_files(files []fs.DirEntry, path string, level int) {
	for _, file := range files {
		filePath := filepath.Join(path, file.Name())
		if info, err := file.Info(); err == nil {
			// if category folder is active, recursively also delete nzb files in level 1 subfolders
			if file.IsDir() && conf.Execute.Category_folder && level < 1 {
				if files, err := os.ReadDir(filePath); err == nil {
					delete_files(files, filePath, level+1)
				}
			} else {
				// zip files are only deleted when save_as_zip is active,
				// otherwise they cannot come from this program and may
				// be unrelated user files in the same folder
				ext := filepath.Ext(file.Name())
				isNzb := ext == ".nzb"
				isZip := ext == ".zip" && conf.Execute.SaveAsZip
				if info.Mode().IsRegular() && time.Since(info.ModTime()) > time.Hour*time.Duration(conf.Execute.CleanUpMaxAge*24) && (isNzb || isZip) {
					Log.Info("Deleting file '%s'", filePath)
					if err := os.Remove(filePath); err != nil {
						Log.Warn("Error deleting file '%s' during cleanup: %v", filePath, err)
					}
				}
			}
		} else {
			Log.Warn("Error reading info for '%s' during cleanup: %v", filePath, err)
		}
	}
}
