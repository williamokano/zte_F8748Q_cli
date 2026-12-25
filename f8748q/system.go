package f8748q

import "context"

// System is the router's condition.
type System struct {
	Device
	CPU         []int64 `json:"cpu_percent"` // one per core
	Memory      int64   `json:"memory_percent"`
	Flash       int64   `json:"flash_percent"`
	Temperature float64 `json:"cpu_celsius"`
	Uptime      int64   `json:"uptime_seconds"`
}

// System reads the router's versions, load, temperature and uptime.
func (c *Client) System(ctx context.Context) (System, error) {
	device, status, err := c.device(ctx)
	if err != nil {
		return System{}, err
	}
	load := status.find("OBJ_CPUMEMUSAGE_ID", "IGD")
	system := System{
		Device:      device,
		CPU:         []int64{},
		Memory:      c.number(load, "MemUsage"),
		Flash:       c.number(status.find("OBJ_FLASHINFO_ID", "IGD"), "Flash_Percent_Used"),
		Temperature: c.decimal(status.find("OBJ_CPU_TEMPERATURE_ID", "IGD"), "CPUTemp"),
		Uptime:      c.number(status.find("OBJ_POWERONTIME_ID", "IGD"), "PowerOnTime"),
	}
	for _, core := range []string{"CpuUsage1", "CpuUsage2", "CpuUsage3", "CpuUsage4"} {
		if load[core] != "" {
			system.CPU = append(system.CPU, c.number(load, core))
		}
	}
	return system, nil
}
