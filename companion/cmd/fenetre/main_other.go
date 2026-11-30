//go:build !windows && !darwin

package main

import "fmt"

func main() {
	fmt.Println("La fenêtre de coop existe pour Windows et macOS. Ici, utilisez le programme coop dans un terminal.")
}
