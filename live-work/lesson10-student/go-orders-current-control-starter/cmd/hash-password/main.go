package main

import (
	"bufio"
	"fmt"
	"log"
	"os"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	scanner := bufio.NewScanner(os.Stdin)

	if !scanner.Scan() || len(scanner.Bytes()) == 0 {
		log.Fatal("password is required")
	}

	hash, err := bcrypt.GenerateFromPassword(scanner.Bytes(), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(string(hash))
}
