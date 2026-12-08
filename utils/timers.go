package utils

import (
	"reflect"
	"time"
)

func SetInterval(p interface{}, interval time.Duration) chan<- bool {
	ticker := time.NewTicker(interval)
	stopIt := make(chan bool)

	go func() {
		for {
			select {
			case <-stopIt:
				return
			case <-ticker.C:
				reflect.ValueOf(p).Call([]reflect.Value{})
			}
		}
	}()

	return stopIt
}

func ClearInterval(stopIt chan<- bool) {
	stopIt <- true
}

func SetTimeout(p interface{}, interval time.Duration) chan<- bool {
	ticker := time.NewTicker(interval)
	stopIt := make(chan bool)

	go func() {
		select {
		case <-stopIt:
			return
		case <-ticker.C:
			reflect.ValueOf(p).Call([]reflect.Value{})
		}
	}()

	return stopIt
}

func ClearTimeout(stopIt chan<- bool) {
	stopIt <- true
}
