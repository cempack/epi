// Package scaffold writes the light bootstrap/ skeleton of a project.
//
// A bootstrap is scratch work for the subject's exercises that nobody grades,
// so it gets a program and nothing else: no tests, no error file, no libmy.
// It keeps the project's src/ and include/ layout so a finished function moves
// across as is, builds with debug information, and ignores its own build
// products so the project's .gitignore stays the project's.
//
// epitech.nvim's :EpitechBootstrap and its VS Code extension's New Bootstrap
// write the same files (lua/epitech/scaffold.lua, bootstrap_templates): keep
// the three in step.
package scaffold

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Dir is the bootstrap's folder inside a project, and its program's name.
const Dir = "bootstrap"

func cHeader(description string, year int) []string {
	return []string{"/*", fmt.Sprintf("** EPITECH PROJECT, %d", year), "** " + Dir, "** File description:",
		"** " + description, "*/"}
}

// BootstrapFiles returns the skeleton: path relative to bootstrap/ → content.
func BootstrapFiles(year int) map[string]string {
	guard := strings.ToUpper(Dir) + "_H_"
	makefile := []string{
		"##", fmt.Sprintf("## EPITECH PROJECT, %d", year), "## " + Dir, "## File description:", "## Makefile", "##",
		"",
		"CC = epiclang",
		"",
		"CPPFLAGS = -I./include",
		"",
		"CFLAGS = -g3",
		"",
		"LDLIBS =",
		"",
		"NAME = " + Dir,
		"",
		"SRC = src/main.c",
		"",
		"OBJ = $(SRC:.c=.o)",
		"",
		"all: $(NAME)",
		"",
		"$(NAME): $(OBJ)",
		"\t$(CC) -o $(NAME) $(OBJ) $(LDLIBS)",
		"",
		"clean:",
		"\trm -f $(OBJ)",
		"",
		"fclean: clean",
		"\trm -f $(NAME)",
		"",
		"re: fclean $(NAME)",
		"",
		".PHONY: all clean fclean re",
	}
	header := append(cHeader("Declarations for the bootstrap", year),
		"", "#ifndef "+guard, "    #define "+guard, "", "#endif")
	main := append(cHeader("Entry point", year),
		"", `#include "`+Dir+`.h"`, "", "int main(void)", "{", "    return 0;", "}")
	join := func(lines []string) string { return strings.Join(lines, "\n") + "\n" }
	return map[string]string{
		"Makefile":              join(makefile),
		"include/" + Dir + ".h": join(header),
		"src/main.c":            join(main),
		".gitignore":            join([]string{"*.o", "vgcore.*", Dir}),
	}
}

// IsSetUp reports whether projectDir's bootstrap/ already has a Makefile.
func IsSetUp(projectDir string) bool {
	_, err := os.Stat(filepath.Join(projectDir, Dir, "Makefile"))
	return err == nil
}

// Bootstrap writes the skeleton into projectDir/bootstrap/, keeping any file
// already there (a subject PDF, earlier work). It does nothing once the
// bootstrap has a Makefile. It returns the files it wrote, relative to
// projectDir and sorted.
func Bootstrap(projectDir string) ([]string, error) {
	if IsSetUp(projectDir) {
		return nil, nil
	}
	var written []string
	for rel, content := range BootstrapFiles(time.Now().Year()) {
		path := filepath.Join(projectDir, Dir, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return written, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return written, err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return written, err
		}
		written = append(written, Dir+"/"+rel)
	}
	sort.Strings(written)
	return written, nil
}
