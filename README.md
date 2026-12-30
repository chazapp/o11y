# o11y

[![Test installation in Minikube](https://github.com/chazapp/o11y/actions/workflows/terraform_tests.yaml/badge.svg)](https://github.com/chazapp/o11y/actions/workflows/terraform_tests.yaml)

## tldr;

<details><summary>Video Demo</summary>  

https://github.com/user-attachments/assets/83833543-e81f-41f9-b076-a557c2c08467

</details>


This Terraform project deploys to a local Minikube cluster a collection of production-ready microservices and observability tools.  
The services are made accessible over HTTPS by a Kubernetes Gateway implemented by Envoy.  
The `docs/` directory contains implementation details about various aspects of the project.



<details><summary>Architecture diagram</summary>

![Architecture diagram](docs/architecture.svg)

</details>


### Usage

Deploy the project by creating a Minikube cluster then apply the Terraform module.
Accessing the Gateway requires `minikube tunnel` to be running in order for the LoadBalancer service to bind to an IP address.


``` bash
$ minikube start
$ minikube tunnel &> /dev/null & # runs tunnel in the background
$ terraform apply
```

Once applied, add the Gateway address to your `/etc/hosts` file:

```bash
$ ADDR=$(kubectl get gateway o11y-gateway -o=jsonpath='{.status.addresses[0].value}' -n apps)
$ printf "$ADDR o11y.local\n$ADDR api.o11y.local" | sudo tee -a /etc/hosts
```

You may now access services via your browser at https://o11y.local

