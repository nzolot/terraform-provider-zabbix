package zabbix

import (
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/nzolot/go-zabbix-api"
)

// HostInterfaceTypes zabbix different interface type
var HostInterfaceTypes = map[string]zabbix.InterfaceType{
	"agent": 1,
	"snmp":  2,
	"ipmi":  3,
	"jmx":   4,
}

func createTerraformTag(host *zabbix.Host) (map[string]interface{}, error) {
	terraformTags := make(map[string]interface{}, len(host.Tags))

	for _, tag := range host.Tags {
		terraformTags[tag.TagName] = tag.Value
	}
	return terraformTags, nil
}

func resourceZabbixHost() *schema.Resource {
	return &schema.Resource{
		Create: resourceZabbixHostCreate,
		Read:   resourceZabbixHostRead,
		Update: resourceZabbixHostUpdate,
		Delete: resourceZabbixHostDelete,
		Schema: map[string]*schema.Schema{
			"host": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				Description: "Technical name of the host.",
			},
			"host_id": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				ForceNew:    true,
				Description: "(readonly) ID of the host",
			},
			"name": &schema.Schema{
				Type:        schema.TypeString,
				Required:    false,
				Optional:    true,
				Computed:    true,
				Description: "Visible name of the host.",
			},
			"monitored": &schema.Schema{
				Type:     schema.TypeBool,
				Default:  true,
				Optional: true,
			},
			//any changes to interface will trigger recreate, zabbix api kinda doesn't
			//work nicely, interface can get linked to various things and replacement
			//simply doesn't work
			"interfaces": &schema.Schema{
				Type:     schema.TypeList,
				Elem:     interfaceSchema,
				Required: true,
				ForceNew: true,
			},
			"groups": &schema.Schema{
				Type:     schema.TypeSet,
				Elem:     &schema.Schema{Type: schema.TypeString},
				Required: true,
			},
			"templates": &schema.Schema{
				Type:     schema.TypeSet,
				Elem:     &schema.Schema{Type: schema.TypeString},
				Optional: true,
			},
			"tags": &schema.Schema{
				Type:        schema.TypeMap,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Optional:    true,
				Description: "Tags for host.",
			},
			"macro": &schema.Schema{
				Type:        schema.TypeMap,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Optional:    true,
				Description: "User macros for the host.",
			},
			"proxy_hostid": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				Default:  "0",
			},
		},
	}
}

func createInterfacesObj(d *schema.ResourceData) (zabbix.HostInterfaces, error) {
	interfaceCount := d.Get("interfaces.#").(int)

	interfaces := make(zabbix.HostInterfaces, interfaceCount)

	for i := 0; i < interfaceCount; i++ {
		prefix := fmt.Sprintf("interfaces.%d.", i)

		interfaceType := d.Get(prefix + "type").(string)

		typeID, ok := HostInterfaceTypes[interfaceType]

		if !ok {
			return nil, fmt.Errorf("%s isnt valid interface type", interfaceType)
		}

		ip := d.Get(prefix + "ip").(string)
		dns := d.Get(prefix + "dns").(string)

		if ip == "" && dns == "" {
			return nil, errors.New("Atleast one of two dns or ip must be set")
		}

		useip := 1

		if ip == "" {
			useip = 0
		}

		main := 1

		if !d.Get(prefix + "main").(bool) {
			main = 1
		}

		interfaces[i] = zabbix.HostInterface{
			IP:    ip,
			DNS:   dns,
			Main:  main,
			Port:  d.Get(prefix + "port").(string),
			Type:  typeID,
			UseIP: useip,
		}
	}

	return interfaces, nil
}

func getHostGroups(d *schema.ResourceData, api *zabbix.API) (zabbix.HostGroupIDs, error) {
	return lookupGroups(d, "Host", api.HostGroupsGet)
}

// getTemplateGroups resolves the group names of a template. Template groups are separate
// objects from host groups since Zabbix 6.2.
func getTemplateGroups(d *schema.ResourceData, api *zabbix.API) (zabbix.HostGroupIDs, error) {
	separate, err := api.VersionAtLeast(6, 2)
	if err != nil {
		return nil, err
	}
	if separate {
		return lookupGroups(d, "Template", api.TemplateGroupsGet)
	}
	return lookupGroups(d, "Host", api.HostGroupsGet)
}

func lookupGroups(d *schema.ResourceData, kind string, get func(zabbix.Params) (zabbix.HostGroups, error)) (zabbix.HostGroupIDs, error) {
	configGroups := d.Get("groups").(*schema.Set)
	setHostGroups := make([]string, configGroups.Len())

	for i, g := range configGroups.List() {
		setHostGroups[i] = g.(string)
	}

	log.Printf("[DEBUG] Groups %v\n", setHostGroups)

	groupParams := zabbix.Params{
		"output": "extend",
		"filter": map[string]interface{}{
			"name": setHostGroups,
		},
	}

	groups, err := get(groupParams)

	if err != nil {
		return nil, err
	}

	if len(groups) < configGroups.Len() {
		log.Printf("[DEBUG] Not all of the specified groups were found on zabbix server")

		for _, n := range configGroups.List() {
			found := false

			for _, g := range groups {
				if n == g.Name {
					found = true
					break
				}
			}

			if !found {
				return nil, fmt.Errorf("%s group %s doesnt exist in zabbix server", kind, n)
			}
			log.Printf("[DEBUG] %s exists on zabbix server", n)
		}
	}

	hostGroups := make(zabbix.HostGroupIDs, len(groups))

	for i, g := range groups {
		hostGroups[i] = zabbix.HostGroupID{
			GroupID: g.GroupID,
		}
	}

	return hostGroups, nil
}

func getTemplates(d *schema.ResourceData, api *zabbix.API) (zabbix.TemplateIDs, error) {
	configTemplates := d.Get("templates").(*schema.Set)
	templateNames := make([]string, configTemplates.Len())

	if configTemplates.Len() == 0 {
		return nil, nil
	}

	for i, g := range configTemplates.List() {
		templateNames[i] = g.(string)
	}

	log.Printf("[DEBUG] Templates %v\n", templateNames)

	groupParams := zabbix.Params{
		"output": "extend",
		"filter": map[string]interface{}{
			"host": templateNames,
		},
	}

	templates, err := api.TemplatesGet(groupParams)

	if err != nil {
		return nil, err
	}

	if len(templates) < configTemplates.Len() {
		log.Printf("[DEBUG] Not all of the specified templates were found on zabbix server")

		for _, n := range configTemplates.List() {
			found := false

			for _, g := range templates {
				if n == g.Name {
					found = true
					break
				}
			}

			if !found {
				return nil, fmt.Errorf("Template %s doesnt exist in zabbix server", n)
			}
			log.Printf("[DEBUG] Template %s exists on zabbix server", n)
		}
	}

	hostTemplates := make(zabbix.TemplateIDs, len(templates))

	for i, t := range templates {
		hostTemplates[i] = zabbix.TemplateID{
			TemplateID: t.TemplateID,
		}
	}

	return hostTemplates, nil
}

func createHostObj(d *schema.ResourceData, api *zabbix.API) (*zabbix.Host, error) {
	host := zabbix.Host{
		Host:       d.Get("host").(string),
		Name:       d.Get("name").(string),
		Status:     0,
		UserMacros: createZabbixMacro(d),
		Tags:       createZabbixTag(d),
	}

	// Zabbix 7.0 replaced proxy_hostid with proxyid + monitored_by, the old
	// parameter is silently ignored there.
	proxyID := d.Get("proxy_hostid").(string)
	v7, err := api.VersionAtLeast(7, 0)
	if err != nil {
		return nil, fmt.Errorf("unable to detect Zabbix server version: %s", err)
	}
	if v7 {
		host.ProxyID = "0"
		host.MonitoredBy = "0"
		if proxyID != "" && proxyID != "0" {
			host.ProxyID = proxyID
			host.MonitoredBy = "1"
		}
	} else {
		host.ProxyHostId = proxyID
	}

	//0 is monitored, 1 - unmonitored host
	if !d.Get("monitored").(bool) {
		host.Status = 1
	}

	hostGroups, err := getHostGroups(d, api)

	if err != nil {
		return nil, err
	}

	host.GroupIds = hostGroups

	interfaces, err := createInterfacesObj(d)

	if err != nil {
		return nil, err
	}

	host.Interfaces = interfaces

	templates, err := getTemplates(d, api)

	if err != nil {
		return nil, err
	}

	host.TemplateIDs = templates

	if host.Tags == nil {
		host.Tags = zabbix.Tags{}
	}

	if host.UserMacros == nil {
		host.UserMacros = zabbix.Macros{}
	}
	return &host, nil
}

func resourceZabbixHostCreate(d *schema.ResourceData, meta interface{}) error {
	api := meta.(*zabbix.API)

	host, err := createHostObj(d, api)

	if err != nil {
		return err
	}

	hosts := zabbix.Hosts{*host}

	err = retryOnSQLError(func() error { return api.HostsCreate(hosts) })

	if err != nil {
		return err
	}

	log.Printf("[DEBUG] Created host id is %s", hosts[0].HostID)
	log.Printf("[DEBUG] All data for host %s", hosts[0].Host)

	d.Set("host_id", hosts[0].HostID)
	d.SetId(hosts[0].HostID)

	return nil
}

func resourceZabbixHostRead(d *schema.ResourceData, meta interface{}) error {
	api := meta.(*zabbix.API)

	log.Printf("[DEBUG] Will read host with id %s", d.Get("host_id").(string))

	host, err := api.HostGetByID(d.Get("host_id").(string))

	if err != nil {
		if objectGone(err) {
			return forgetResource(d, "Host")
		}
		return err
	}

	log.Printf("[DEBUG] Host name is %s", host.Name)

	d.Set("host", host.Host)
	d.Set("name", host.Name)

	proxyID := host.ProxyHostId // Zabbix < 7.0
	if proxyID == "" {
		proxyID = host.ProxyID // Zabbix >= 7.0
	}
	if proxyID == "" {
		proxyID = "0"
	}
	d.Set("proxy_hostid", proxyID)

	d.Set("monitored", host.Status == 0)

	templates, err := api.TemplatesGet(zabbix.Params{
		"output":       "extend",
		"selectMacros": "extend",
		"selectTags":   "extend",
		"hostids": []string{
			d.Id(),
		},
	})

	if err != nil {
		return err
	}

	templateNames := make([]string, len(templates))

	for i, t := range templates {
		templateNames[i] = t.Host
	}

	// A host created without templates keeps null in state; setting [] would show up as a change outside of Terraform.
	if len(templateNames) > 0 || d.Get("templates").(*schema.Set).Len() > 0 {
		d.Set("templates", templateNames)
	}

	groups, err := api.HostGroupsGet(zabbix.Params{
		"output": "extend",
		"hostids": []string{
			d.Id(),
		},
	})

	if err != nil {
		return err
	}

	groupNames := make([]string, len(groups))

	for i, g := range groups {
		groupNames[i] = g.Name
	}

	d.Set("groups", groupNames)
	terraformTags, err := createTerraformTag(host)
	log.Printf("[DEBUG] Host tags is %s", host.Tags)
	if err != nil {
		return err
	}
	d.Set("tags", terraformTags)

	terraformMacros, err := createTerraformMacroHost(host)
	if err != nil {
		return err
	}
	d.Set("macro", terraformMacros)

	return nil
}

func resourceZabbixHostUpdate(d *schema.ResourceData, meta interface{}) error {
	api := meta.(*zabbix.API)

	host, err := createHostObj(d, api)

	if err != nil {
		return err
	}

	host.HostID = d.Id()

	//interfaces can't be updated, changes will trigger recreate
	//sending previous values will also fail the update
	host.Interfaces = nil

	hosts := zabbix.Hosts{*host}

	err = api.HostsUpdate(hosts)

	if err != nil {
		return err
	}

	log.Printf("[DEBUG] Created host id is %s", hosts[0].HostID)

	return nil
}

func resourceZabbixHostDelete(d *schema.ResourceData, meta interface{}) error {
	api := meta.(*zabbix.API)

	return api.HostsDeleteByIds([]string{d.Id()})
}

func createTerraformMacroHost(host *zabbix.Host) (map[string]interface{}, error) {
	terraformMacros := make(map[string]interface{}, len(host.UserMacros))

	for _, macro := range host.UserMacros {
		var name string
		if noPrefix := strings.Split(macro.MacroName, "{$"); len(noPrefix) == 2 {
			name = noPrefix[1]
		} else {
			return nil, fmt.Errorf("Invalid macro name \"%s\"", macro.MacroName)
		}
		if noSuffix := strings.Split(name, "}"); len(noSuffix) == 2 {
			name = noSuffix[0]
		} else {
			return nil, fmt.Errorf("Invalid macro name \"%s\"", macro.MacroName)
		}
		terraformMacros[name] = macro.Value
	}
	return terraformMacros, nil
}
