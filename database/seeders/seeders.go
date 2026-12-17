package seeders

import laravel "go.laravel.com"

var All = []laravel.Seeder{
	{Name: "builtin_presets", Run: builtinPresets},
}
