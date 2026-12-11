resource "axisnow_origin_object" "example" {
  name      = "example-origin"
  algorithm = "weight_round_robin"

  primary_cluster = [
    { ip = "1.2.3.4", weight = 5 },
    { ip = "origin.example.com", weight = 1 },
  ]

  backup_cluster = [
    { ip = "backup.example.com", weight = 3 },
  ]

  dns_resolver_mode    = "customized"
  dns_resolver_servers = ["udp://8.8.8.8:53"]

  health_check = {
    down_time = 30

    passive = {
      window    = 60
      max_fails = 5
    }

    active = {
      protocol = "tcp"
      port     = 443
    }
  }
}
