//go:build !production

package main

// production is false in plain builds, which honour DAIKU_APP_DEV_URL.
const production = false
