resource "kubernetes_namespace" "tools_namespace" {
  metadata {
    name = var.tools_namespace
  }
}

resource "kubernetes_namespace" "eg-namespace" {
  metadata {
    name = var.gw_namespace
  }
}

resource "helm_release" "metrics-server" {
  name       = "metrics-server"
  repository = "https://kubernetes-sigs.github.io/metrics-server"
  chart      = "metrics-server"
  version    = "3.14.0"

  namespace =  var.tools_namespace

  set_list {
    name = "args"
    value = [
      "--kubelet-insecure-tls"
    ]
  }
}

resource "helm_release" "kube-prometheus-stack" {
  name       = "kube-prometheus-stack"
  repository = "https://prometheus-community.github.io/helm-charts"
  chart      = "kube-prometheus-stack"
  version    = "96.3.0"
  
  namespace  = var.tools_namespace

  values = [
    var.kube-prometheus-stack-override != null ? var.kube-prometheus-stack-override : "${file("${path.module}/configs/kube-prometheus-stack.yaml")}"
  ]

  depends_on = [ 
    helm_release.envoy-gateway
   ]
}


resource "helm_release" "grafana" {
  name       = "grafana"
  repository = "https://grafana-community.github.io/helm-charts"
  chart      = "grafana"
  version    = "15.1.0"

  namespace  = var.tools_namespace

  values = [
    var.grafana-override != null ? var.grafana-override : "${file("${path.module}/configs/grafana.yaml")}"
  ]
  depends_on = [
    helm_release.kube-prometheus-stack
  ]
}

resource "helm_release" "loki" {
  name       = "loki"
  repository = "https://grafana-community.github.io/helm-charts"
  chart      = "loki"
  version    = "22.6.0"

  namespace  = var.tools_namespace

  values = [
    var.loki-override != null ? var.loki-override : "${file("${path.module}/configs/loki.yaml")}"
  ]
  depends_on = [
    helm_release.kube-prometheus-stack
  ]
}

resource "helm_release" "minio" {
  name       = "minio"
  repository = "https://charts.min.io/"
  chart      = "minio"
  version    = "5.4.0"

  namespace  = var.tools_namespace

  values = [
    var.minio-override != null ? var.minio-override : "${file("${path.module}/configs/minio.yaml")}"
  ]
  depends_on = [
    helm_release.kube-prometheus-stack
  ]
}

resource "helm_release" "tempo" {
  name       = "tempo"
  repository = "https://grafana.github.io/helm-charts/"
  chart      = "tempo"
  version    = "1.9.0"

  namespace  = var.tools_namespace

  values = [
    var.tempo-override != null ? var.tempo-override : "${file("${path.module}/configs/tempo.yaml")}"
  ]

  depends_on = [
    helm_release.kube-prometheus-stack
  ]
}

resource "helm_release" "alloy" {
  name    = "alloy"
  repository = "https://grafana.github.io/helm-charts/"
  chart      = "alloy"
  version    = "1.5.1"
  namespace = var.tools_namespace

  values = [
    "${file("${path.module}/configs/alloy/alloy.yaml")}",
  ]
  depends_on = [ 
    kubernetes_config_map.alloy-config,
    helm_release.kube-prometheus-stack
   ]
}

resource "kubernetes_config_map" "alloy-config" {
  metadata {
    name = "alloy-config"
    namespace = var.tools_namespace
  }
  data = {
    config = "${file("${path.module}/configs/alloy/config.alloy")}"
  }
}

resource "helm_release" "envoy-gateway" {
  name = "envoy-gateway"
  repository = "oci://docker.io/envoyproxy"
  chart = "gateway-helm"
  version = "1.10.1"
 
  namespace = var.gw_namespace

  depends_on = [
    helm_release.kube-prometheus-stack
  ]
}