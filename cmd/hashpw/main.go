package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

func main() {
	password, err := readPassword()
	if err != nil || len(password) == 0 || len(password) > 72 {
		fmt.Fprintln(os.Stderr, "请输入有效密码，最多 72 个字节。")
		os.Exit(1)
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		fmt.Fprintln(os.Stderr, "密码哈希生成失败。")
		os.Exit(1)
	}
	fmt.Println(string(hash))
}

func readPassword() ([]byte, error) {
	switch len(os.Args) {
	case 2:
		return []byte(os.Args[1]), nil
	case 1:
		fd := int(os.Stdin.Fd())
		if term.IsTerminal(fd) {
			fmt.Fprint(os.Stderr, "请输入登录密码（输入内容隐藏）：")
			password, err := term.ReadPassword(fd)
			fmt.Fprintln(os.Stderr)
			return password, err
		}
		reader := bufio.NewReaderSize(os.Stdin, 128)
		line, err := reader.ReadSlice('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		return []byte(strings.TrimRight(string(line), "\r\n")), nil
	default:
		return nil, errors.New("too many arguments")
	}
}
