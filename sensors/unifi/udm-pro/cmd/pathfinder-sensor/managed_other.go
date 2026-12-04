//go:build !linux

package main

import "errors"

func managedObserve([]string)error{return errors.New("managed live capture requires Linux")}
