package f8748q

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
)

const (
	dhcpPage            = "lanMgrIpv4"
	reservationEndpoint = "Localnet_LanMgrIpv4_DHCPStaticRule_lua.lua"
)

// Reservation gives a device the same address every time.
type Reservation struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	MAC  string `json:"mac"`
	IP   string `json:"ip"`
}

func (r Reservation) itemID() string { return r.ID }

func (r Reservation) content() Reservation {
	r.ID, r.MAC = "", canonicalMAC(r.MAC)
	return r
}

// Validate checks a new reservation without contacting the router. It ignores
// the ID.
func (r Reservation) Validate() error {
	return ReservationUpdate{Name: &r.Name, MAC: &r.MAC, IP: &r.IP}.Validate()
}

// ReservationUpdate holds the settings to change; nil fields are left alone.
type ReservationUpdate struct{ Name, MAC, IP *string }

// Validate checks the update without contacting the router.
func (u ReservationUpdate) Validate() error {
	if u == (ReservationUpdate{}) {
		return errors.New("nothing to change")
	}
	if u.Name != nil {
		// Found by trying: the router refuses 31 bytes, and its page 11 characters.
		if length := len(*u.Name); length < 1 || length > 30 || !printable(*u.Name) {
			return errors.New("name must be 1 to 30 printable characters, or fewer with accents or symbols, which count as 2 to 4")
		}
	}
	if u.MAC != nil {
		mac, err := net.ParseMAC(*u.MAC)
		if err != nil || len(mac) != 6 || mac[0]&1 != 0 || bytes.Equal(mac, make([]byte, 6)) {
			return errors.New("MAC must be the address of one device, such as 00:00:5e:00:53:30")
		}
	}
	if u.IP != nil {
		if _, ok := parseIPv4(*u.IP); !ok {
			return errors.New("IP must be an IPv4 address")
		}
	}
	return nil
}

// Apply returns the reservation with the settings of the update.
func (u ReservationUpdate) Apply(r Reservation) Reservation {
	if u.Name != nil {
		r.Name = *u.Name
	}
	if u.MAC != nil {
		r.MAC = canonicalMAC(*u.MAC)
	}
	if u.IP != nil {
		r.IP = *u.IP
	}
	return r
}

// canonicalMAC makes different ways to write the same address equal.
func canonicalMAC(text string) string {
	if mac, err := net.ParseMAC(text); err == nil {
		return mac.String()
	}
	return strings.ToLower(text)
}

// ParseReservationID returns the canonical form of an ID, such as Bd1 for "bd1".
func ParseReservationID(id string) (string, error) {
	return parseItemID(id, "Bd", "reservation")
}

// ListReservations returns the fixed addresses.
func (c *Client) ListReservations(ctx context.Context) ([]Reservation, error) {
	list, _, err := c.reservations(ctx)
	return list, err
}

// reservations also returns the full ID of each reservation.
func (c *Client) reservations(ctx context.Context) ([]Reservation, []string, error) {
	if _, err := c.openPage(ctx, dhcpPage); err != nil {
		return nil, nil, err
	}
	data, err := c.read(ctx, reservationEndpoint)
	if err != nil {
		return nil, nil, err
	}
	list, ids := []Reservation{}, []string{}
	for _, r := range data["OBJ_DHCPBIND_ID"] {
		list = append(list, Reservation{ID: lastPart(r["_InstID"]), Name: r["Name"], MAC: r["MACAddr"], IP: r["IPAddr"]})
		ids = append(ids, r["_InstID"])
	}
	return list, ids, nil
}

// findReservation returns all reservations, and the position and full ID of one.
func (c *Client) findReservation(ctx context.Context, id string) ([]Reservation, int, string, error) {
	id, err := ParseReservationID(id)
	if err != nil {
		return nil, 0, "", err
	}
	list, ids, err := c.reservations(ctx)
	if err != nil {
		return nil, 0, "", err
	}
	i := slices.IndexFunc(list, func(r Reservation) bool { return r.ID == id })
	if i < 0 {
		return nil, 0, "", fmt.Errorf("router has no reservation %s", id)
	}
	return list, i, ids[i], nil
}

// AddReservation adds a fixed address, ignoring its ID, and confirms the result
// by reading it back. The returned reservation has the ID that the router gave
// it. After an error, list the reservations before trying again: it may have
// been added.
func (c *Client) AddReservation(ctx context.Context, r Reservation) (Reservation, error) {
	if err := r.Validate(); err != nil {
		return Reservation{}, err
	}
	r.MAC = canonicalMAC(r.MAC)
	before, err := c.ListReservations(ctx)
	if err != nil {
		return Reservation{}, err
	}
	if err := c.checkReservation(ctx, before, Reservation{}, r); err != nil {
		return Reservation{}, err
	}
	c.log.Info("adding reservation", "name", r.Name)
	if err := c.submit(ctx, dhcpPage, reservationEndpoint, "Apply", reservationForm("-1", r)); err != nil {
		return Reservation{}, fmt.Errorf("add reservation: %w", err)
	}
	after, err := confirmList(ctx, c, "new reservation", c.ListReservations, before, append(slices.Clone(before), r))
	if err != nil {
		return Reservation{}, fmt.Errorf("add reservation: %w", err)
	}
	added := findAdded(before, after, r)
	c.log.Info("reservation added", "id", added.ID)
	return added, nil
}

// UpdateReservation changes one reservation and confirms the result by reading
// it back. It returns the changed reservation.
func (c *Client) UpdateReservation(ctx context.Context, id string, update ReservationUpdate) (Reservation, error) {
	if err := update.Validate(); err != nil {
		return Reservation{}, err
	}
	before, i, fullID, err := c.findReservation(ctx, id)
	if err != nil {
		return Reservation{}, err
	}
	current := before[i]
	r := update.Apply(current)
	if r.content() == current.content() {
		c.log.Info("reservation is already as requested", "id", r.ID)
		return current, nil
	}
	if err := c.checkReservation(ctx, slices.Delete(slices.Clone(before), i, i+1), current, r); err != nil {
		return Reservation{}, err
	}
	c.log.Info("changing reservation", "id", r.ID, "name", current.Name)
	if err := c.submit(ctx, dhcpPage, reservationEndpoint, "Apply", reservationForm(fullID, r)); err != nil {
		return Reservation{}, fmt.Errorf("%s: %w", r.ID, err)
	}
	want := slices.Clone(before)
	want[i] = r
	after, err := confirmList(ctx, c, r.ID, c.ListReservations, before, want)
	if err != nil {
		return Reservation{}, fmt.Errorf("%s: %w", r.ID, err)
	}
	c.log.Info("reservation changed", "id", r.ID)
	return findContent(after, r, func(id string) bool { return id == r.ID }), nil
}

// RemoveReservation removes one reservation, confirms that it is gone, and
// returns what it was.
func (c *Client) RemoveReservation(ctx context.Context, id string) (Reservation, error) {
	before, i, fullID, err := c.findReservation(ctx, id)
	if err != nil {
		return Reservation{}, err
	}
	r := before[i]
	c.log.Info("removing reservation", "id", r.ID, "name", r.Name)
	if err := c.submit(ctx, dhcpPage, reservationEndpoint, "Delete", reservationForm(fullID, r)); err != nil {
		return Reservation{}, fmt.Errorf("%s: %w", r.ID, err)
	}
	if _, err := confirmList(ctx, c, r.ID, c.ListReservations, before, slices.Delete(slices.Clone(before), i, i+1)); err != nil {
		return Reservation{}, fmt.Errorf("%s: %w", r.ID, err)
	}
	c.log.Info("reservation removed", "id", r.ID)
	return r, nil
}

// reservationForm lists what the page's buttons send, in the same order.
func reservationForm(id string, r Reservation) []field {
	return []field{{"_InstID", id}, {"MACAddr", r.MAC}, {"IPAddr", r.IP}, {"Name", r.Name}}
}

// checkReservation refuses addresses that can't work. It only looks at what
// changes, so that a reservation made elsewhere can still be renamed.
func (c *Client) checkReservation(ctx context.Context, others []Reservation, current, r Reservation) error {
	for _, other := range others {
		if r.IP != current.IP && other.IP == r.IP {
			return fmt.Errorf("%s is already reserved by %s", r.IP, other.ID)
		}
		if r.MAC != current.MAC && canonicalMAC(other.MAC) == r.MAC {
			return fmt.Errorf("%s already has a reservation: %s", r.MAC, other.ID)
		}
	}
	if r.IP == current.IP {
		return nil
	}
	settings, err := c.DHCP(ctx)
	if err != nil {
		return err
	}
	lan, err := settings.lan()
	if err != nil {
		return err
	}
	return lan.check(r.IP)
}

// lan is the local network, as the router's own address and the netmask.
type lan netip.Prefix

func (d DHCP) lan() (lan, error) {
	router, ok := parseIPv4(d.RouterIP)
	mask := net.ParseIP(d.Netmask).To4()
	if !ok || mask == nil {
		return lan{}, errors.New("router did not return its address and netmask")
	}
	bits, size := net.IPMask(mask).Size()
	if size == 0 || bits == 0 {
		return lan{}, errors.New("router returned an invalid netmask")
	}
	return lan(netip.PrefixFrom(router, bits)), nil
}

// check returns an error if a device can't use the address.
func (l lan) check(ip string) error {
	prefix := netip.Prefix(l)
	addr, ok := parseIPv4(ip)
	network := prefix.Masked()
	switch {
	case !ok || !network.Contains(addr):
		return fmt.Errorf("%s is not in the local network %s", ip, network)
	case addr == prefix.Addr():
		return fmt.Errorf("%s is the router's own address", ip)
	case addr == network.Addr():
		return fmt.Errorf("%s is the address of the network itself", ip)
	case !network.Contains(addr.Next()):
		return fmt.Errorf("%s is the broadcast address", ip)
	}
	return nil
}
