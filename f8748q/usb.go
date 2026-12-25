package f8748q

import "context"

// USBStorage is a storage device plugged into the router.
type USBStorage struct {
	Name  string `json:"name"`
	Total int64  `json:"total_kib"`
	Free  int64  `json:"free_kib"`
}

// ListUSBStorage returns the connected storage devices. The field names come
// from the router's page: this was never tried with a device plugged in.
func (c *Client) ListUSBStorage(ctx context.Context) ([]USBStorage, error) {
	if _, err := c.openPage(ctx, "localNetStatus"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "usb_usbdevs_lua.lua")
	if err != nil {
		return nil, err
	}
	list := []USBStorage{}
	for _, u := range data["OBJ_USBSTORAGE_ID"] {
		list = append(list, USBStorage{Name: u["DiskName"], Total: c.number(u, "StorBlockSize"), Free: c.number(u, "StorFreeSize")})
	}
	return list, nil
}
