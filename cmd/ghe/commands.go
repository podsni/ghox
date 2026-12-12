package main

import (
	"fmt"
	"os"
)

// Legacy ghe command - redirects to ghox
func main() {
	fmt.Println("ghe has been renamed to ghox")
	fmt.Println("Please use 'ghox' instead")
	os.Exit(0)
}
