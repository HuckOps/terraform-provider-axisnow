resource "axisnow_endpoint" "example" {
  name = "example-endpoint"
  type = "http"

  conf = {
    client_address = {
      address = ["www.example.com"]
    }
    listen = {
      http_ports  = ["80"]
      https_ports = ["443"]
    }
    origin = {
      object_uuid = axisnow_origin_object.example.uuid
      protocol    = "http"
      port        = 8080
    }
  }
}

resource "axisnow_endpoint" "example_routes" {
  name = "example-endpoint-routes"
  type = "http"

  conf = {
    client_address = {
      address = ["api.example.com"]
    }
    routes = [
      {
        path  = "/api/*"
        ports = ["80"]
        origin = {
          object_uuid = axisnow_origin_object.example.uuid
        }
      },
      {
        path = "/*"
        origin = {
          object_uuid = axisnow_origin_object.example.uuid
          protocol    = "follow"
        }
      },
    ]
  }
}

resource "axisnow_endpoint" "example_tcp" {
  name = "example-endpoint-tcp"
  type = "tcp"

  conf = {
    client_address = {
      address = ["tcp.example.com"]
    }
    proxy = [
      {
        tcp_ports = ["16666"]
        origin = {
          object_uuid = axisnow_origin_object.example.uuid
          port        = 7000
        }
      },
    ]
  }
}
