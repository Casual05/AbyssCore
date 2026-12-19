package main

import (
	"errors"
	"github.com/beevik/etree"
	"os"
	"path/filepath"
	"strings"
)

type PermissionRecord struct {
	Name, Account, Permissions, Preset string
	Commands                           []string
}

func savedPermissions() (any, error) {
	d, _, e := xmlFile(filepath.Join("Data", "clientpermissions.xml"))
	if os.IsNotExist(e) {
		return J{"missing": true}, nil
	}
	if e != nil {
		return nil, e
	}
	return parsePermissions(d)
}
func parsePermissions(d *etree.Document) (any, error) {
	if d.Root() == nil || !strings.EqualFold(d.Root().Tag, "ClientPermissions") {
		return nil, errors.New("权限文件格式不正确")
	}
	list := []PermissionRecord{}
	for _, el := range d.Root().ChildElements() {
		if !strings.EqualFold(el.Tag, "Client") {
			continue
		}
		r := PermissionRecord{Name: attr(el, "name"), Permissions: attr(el, "permissions"), Preset: attr(el, "preset")}
		for _, key := range []string{"accountid", "steamid", "address", "endpoint", "ip"} {
			if r.Account = attr(el, key); r.Account != "" {
				break
			}
		}
		for _, cmd := range el.ChildElements() {
			if name := attr(cmd, "name"); strings.EqualFold(cmd.Tag, "command") && name != "" {
				r.Commands = append(r.Commands, name)
			}
		}
		list = append(list, r)
	}
	return J{"list": list}, nil
}
