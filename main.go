package main

import (
	laravel "go.laravel.com"

	"mosaic/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
