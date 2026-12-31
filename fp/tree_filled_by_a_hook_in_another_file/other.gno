package treefilledbyahookinanotherfile

var hook func()

func SetHook(cur realm, f func()) { hook = f }

func fill() { if hook != nil { hook() } }
