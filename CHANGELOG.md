## 1.0.17 (December 04, 2026)

NOTES:

* Tested with Zabbix 6.0, 6.2, 6.4 and 7.0. Zabbix 7.2 is not supported yet
* Built with Go 1.27 and go-zabbix-api v1.0.13-dev
* An object that was deleted on the Zabbix server outside of Terraform is now removed from the state during refresh and created again by the next apply. Before, the refresh failed with "Expected exactly one result". Errors of the connection or of the API are still reported and never remove anything from the state

FEATURES:
* Zabbix 7.0 support: `zabbix_proxy` keeps its attributes, they are translated to the 7.0 API (`name`, `operating_mode`, `allowed_addresses`, `address`, `port`), and `proxy_hostid` of `zabbix_host` is sent as `proxyid` and `monitored_by`
* The API token is sent in the `Authorization: Bearer` header on Zabbix 6.4 and newer, older servers still get it in the request body. The server version is read once with `apiinfo.version`

IMPROVEMENTS:
* Retry create of hosts, host groups and proxies on the database error that Zabbix 7.0 returns when the first objects are created in an empty database
* Updated GitHub actions and Go version of the build

BUG FIXES:
* Items, item prototypes and LLD rules no longer send parameters that Zabbix 6.4 and newer reject (`data_type`, `delta`, `hosts`, `hostid` and `ruleid` on update)
* `zabbix_template` uses template groups on Zabbix 6.2 and newer, `linked_template` works and templates that were already unlinked are not cleared again
* `zabbix_host` no longer shows `templates` and trigger dependencies as changed outside of Terraform after create
* Passive `zabbix_proxy` on Zabbix 6.x
* `zabbix_template_link` is removed from the state when its template no longer exists

## 0.1.0 (March 27, 2020)

NOTES:

* Tested with Zabbix 3.2, 3.4, 4.0 and 4.4
* First release of the Claranet fork

FEATURES:
* **New Data Source:** `zabbix_server` ([#XX]())
* **New Resource:** `zabbix_item` ([#XX]())
* **New Resource:** `zabbix_trigger` ([#XX]())
* **New Resource:** `zabbix_template` ([#XX]())
* **New Resource:** `zabbix_template_link` ([#XX]())
* **New Resource:** `zabbix_lld_rule` ([#XX]())
* **New Resource:** `zabbix_item_prototype` ([#XX]())
* **New Resource:** `zabbix_trigger_prototype` ([#XX]())

IMPROVEMENTS:
* Retry create and delete operations on transient failures

BUG FIXES:
* Resolve issue when api.Version() is called concurrently to other methods

## 0.0.4 (May 23, 2019)

NOTES:

* Support terraform 0.12 (upstream release)

## 0.0.3 (May 23, 2019)

NOTES:

* Support terraform 0.10.x (upstream release)

## 0.0.2 (July 05, 2017)

NOTES:

* Support terraform 0.9.11 (upstream release)


## 0.0.1 (February 21, 2017)

NOTES:

* First release (upstream release)