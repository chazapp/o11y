resource "kubernetes_namespace" "services_namespace" {
  metadata {
    name = "services"
  }
}

resource "helm_release" "gateway" {
  name = "gateway"
  chart = "${path.module}/services/gateway/charts"
  version = "1.0.0"
  namespace = "services"
  depends_on = [
    helm_release.envoy-gateway
  ]
}

resource "helm_release" "landing" {
  name      = "landing"
  chart     = "${path.module}/services/landing/charts"
  version   = "0.1.0"
  namespace = "services"
  depends_on = [ helm_release.gateway ]
}

resource "helm_release" "url-shortner" {
  name      = "url-shortner"
  chart     = "${path.module}/services/url-shortner/charts"
  version   = "0.1.0"
  namespace = "services"
  depends_on = [ helm_release.gateway ]
}

resource "helm_release" "auth" {
  name      = "auth"
  chart     = "${path.module}/services/auth/charts"
  version   = "0.1.0"
  namespace = "services"
  depends_on = [
    helm_release.gateway,
    data.external.keygen,
    helm_release.kube-prometheus-stack
  ]

  set_sensitive {
    name  = "secrets.jwt.privateKey"
    value = data.external.keygen.result.privateKey
  }

  set_sensitive {
    name  = "secrets.jwt.publicKey"
    value = data.external.keygen.result.publicKey
  }
}

resource "null_resource" "keygen" {
  provisioner "local-exec" {
    command = <<EOT
      go install github.com/go-jose/go-jose/v4/jose-util@latest
      mkdir -p .runtime/ && cd .runtime
      jose-util generate-key -use sig -alg RS256
      mv jwk-*-priv.json privateKey.json
      mv jwk-*-pub.json publicKey.json
    EOT
  }
}

data "external" "keygen" {
  depends_on = [ null_resource.keygen ]

  program = ["bash", "-c", "./scripts/tf-get-jwt-keys.sh"]
}
