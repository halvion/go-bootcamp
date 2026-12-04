package main

import (
	"fmt"
	"os"

	"blu/services"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Commands:")
		fmt.Println("	1. create_account <name> <amount>")
		fmt.Println("	2. transfer <from> <to> <amount>")
		fmt.Println("	3. add_deposit <name> <amount>")
		fmt.Println("	4. accrue_interest")
		return
	}

	input := os.Args[1:]
	var err error

	switch input[0] {
	case "create_account":
		if len(input) != 3 {
			fmt.Println("Usage: create_account <name> <amount>")
			return
		}
		name := input[1]
		amount := input[2]
		err = services.CreateAccount(name, amount)
	case "transfer":
		if len(input) != 4 {
			fmt.Println("Usage: transfer <from> <to> <amount>")
			return
		}
		from := input[1]
		to := input[2]
		amount := input[3]
		err = services.Transfer(from, to, amount)
	case "add_deposit":
		if len(input) != 3 {
			fmt.Println("Usage: add_deposit <name> <amount>")
			return
		}
		name := input[1]
		amount := input[2]
		err = services.AddDeposit(name, amount)
	case "accrue_interest":
		err = services.AccrueInterest()
	default:
		fmt.Println("Unknown command:", input[0])
		fmt.Println("Available commands:")
		fmt.Println("	1. create_account <name> <amount>")
		fmt.Println("	2. transfer <from> <to> <amount>")
		fmt.Println("	3. add_deposit <name> <amount>")
		fmt.Println("	4. accrue_interest")
		return
	}

	if err != nil {
		fmt.Println("Error:", err)
		return
	}
	fmt.Println("Success")
}
