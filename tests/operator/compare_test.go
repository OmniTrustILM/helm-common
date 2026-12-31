// The test renders each case twice: as the spec of a Connector with the builders of the operator, and as the
// values of the test chart with Helm. It is in package connector because the builders are internal to the
// operator; run.sh copies it into a checkout.
package connector

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	otilmv1alpha1 "github.com/OmniTrustILM/operator/api/v1alpha1"
)

const chartName = "example-connector"

// The chart has no part that corresponds to these fields: the operator calls the connector itself for the
// health check, and registers it itself.
var operatorOnly = map[string]bool{"healthCheck": true, "registration": true}

func TestChartMatchesOperator(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(os.Getenv("CASES"), "*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no cases in CASES=%q: %v", os.Getenv("CASES"), err)
	}
	covered := map[string]any{}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(raw, &covered); err != nil {
			t.Fatal(err)
		}
		t.Run(filepath.Base(file), func(t *testing.T) { compareCase(t, file, raw) })
	}

	spec := reflect.TypeFor[otilmv1alpha1.ConnectorSpec]()
	for i := range spec.NumField() {
		name, _, _ := strings.Cut(spec.Field(i).Tag.Get("json"), ",")
		if _, ok := covered[name]; !ok && !operatorOnly[name] {
			t.Errorf("no case sets spec.%s", name)
		}
	}
}

func compareCase(t *testing.T, file string, raw []byte) {
	conn := &otilmv1alpha1.Connector{}
	conn.Name = chartName
	conn.Namespace = "example"
	if err := yaml.UnmarshalStrict(raw, &conn.Spec); err != nil {
		t.Fatalf("the case is not a Connector spec: %v", err)
	}
	want := map[string]client.Object{}
	add := func(kind string, object client.Object) {
		if reflect.ValueOf(object).IsNil() {
			return
		}
		ApplyCommonMetadata(object, conn, CommonMetadata{})
		want[kind] = object
	}
	add("ServiceAccount", BuildServiceAccount(conn))
	add("Service", BuildService(conn))
	add("Deployment", BuildDeployment(conn, "checksum"))
	add("PodDisruptionBudget", BuildPDB(conn))
	add("ServiceMonitor", BuildServiceMonitor(conn))
	// The operator creates the policy by default, the chart only on request.
	if conn.Spec.NetworkPolicy != nil {
		add("NetworkPolicy", BuildNetworkPolicy(conn, ""))
	}
	if account := conn.Spec.ServiceAccount; account != nil && account.Create != nil && !*account.Create {
		delete(want, "ServiceAccount")
	}

	got := renderChart(t, file, ChildResourceName(conn))
	for kind := range got {
		if want[kind] == nil {
			t.Errorf("only the chart renders the %s", kind)
		}
	}
	for kind, object := range want {
		if got[kind] == nil {
			t.Errorf("only the operator renders the %s", kind)
			continue
		}
		if diff := cmp.Diff(normalize(t, object, conn), normalize(t, got[kind], conn)); diff != "" {
			t.Errorf("%s differs (-operator +chart):\n%s", kind, diff)
		}
	}
}

func renderChart(t *testing.T, values, fullname string) map[string]client.Object {
	command := exec.Command("helm", "template", chartName, os.Getenv("CHART"), "--namespace", "example",
		"--values", values, "--set", "fullnameOverride="+fullname)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, stderr.String())
	}
	objects := map[string]client.Object{
		"ServiceAccount":      &corev1.ServiceAccount{},
		"Service":             &corev1.Service{},
		"Deployment":          &appsv1.Deployment{},
		"PodDisruptionBudget": &policyv1.PodDisruptionBudget{},
		"ServiceMonitor":      &monitoringv1.ServiceMonitor{},
		"NetworkPolicy":       &networkingv1.NetworkPolicy{},
	}
	rendered := map[string]client.Object{}
	for _, document := range strings.Split(string(output), "\n---\n") {
		var header struct{ Kind string }
		if err := yaml.Unmarshal([]byte(document), &header); err != nil {
			t.Fatal(err)
		}
		object := objects[header.Kind]
		if object == nil || rendered[header.Kind] != nil {
			t.Fatalf("unexpected object of kind %q", header.Kind)
		}
		if err := yaml.UnmarshalStrict([]byte(document), object); err != nil {
			t.Fatalf("%s is not valid: %v", header.Kind, err)
		}
		rendered[header.Kind] = object
	}
	return rendered
}

// normalize removes the differences that are intended and returns the object as plain data.
func normalize(t *testing.T, object client.Object, conn *otilmv1alpha1.Connector) map[string]any {
	switch object := object.(type) {
	case *appsv1.Deployment:
		normalizeDeployment(object)
	case *networkingv1.NetworkPolicy:
		normalizeNetworkPolicy(object, conn)
	}
	raw, err := yaml.Marshal(object)
	if err != nil {
		t.Fatal(err)
	}
	var plain map[string]any
	if err := yaml.Unmarshal(raw, &plain); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"kind", "apiVersion", "status"} {
		delete(plain, field)
	}
	delete(plain["metadata"].(map[string]any), "namespace")
	removeIdentity(plain)
	return plain
}

// normalizeDeployment also sets the defaults of the API server that one of the two leaves out.
func normalizeDeployment(deployment *appsv1.Deployment) {
	if deployment.Spec.Strategy.Type == "" {
		quarter := intstr.FromString("25%")
		deployment.Spec.Strategy = appsv1.DeploymentStrategy{
			Type:          appsv1.RollingUpdateDeploymentStrategyType,
			RollingUpdate: &appsv1.RollingUpdateDeployment{MaxSurge: &quarter, MaxUnavailable: &quarter},
		}
	}
	pod := &deployment.Spec.Template.Spec
	connector := &pod.Containers[0]
	connector.Name = chartName
	// The chart does not add the additional ports to the container.
	connector.Ports = connector.Ports[:1]
	connector.Ports[0].Protocol = corev1.ProtocolTCP
	for _, variable := range connector.Env {
		if variable.ValueFrom != nil && variable.ValueFrom.FieldRef != nil {
			variable.ValueFrom.FieldRef.APIVersion = "v1"
		}
	}
	for _, container := range slices.Concat(pod.Containers, pod.InitContainers) {
		if container.SecurityContext != nil && container.SecurityContext.Privileged == nil {
			container.SecurityContext.Privileged = new(false)
		}
	}
}

// normalizeNetworkPolicy replaces the name of an additional port, which the operator uses, with its number.
func normalizeNetworkPolicy(policy *networkingv1.NetworkPolicy, conn *otilmv1alpha1.Connector) {
	numbers := map[string]int32{}
	for _, port := range conn.Spec.AdditionalPorts {
		numbers[port.Name] = port.Port
	}
	for _, rule := range policy.Spec.Ingress {
		for i := range rule.Ports {
			if number, ok := numbers[rule.Ports[i].Port.StrVal]; ok {
				rule.Ports[i].Port = new(intstr.FromInt32(number))
			}
		}
	}
}

// removeIdentity removes the labels and annotations that name the installer, and the maps left empty by that.
func removeIdentity(value any) {
	switch value := value.(type) {
	case map[string]any:
		maps.DeleteFunc(value, func(key string, item any) bool {
			removeIdentity(item)
			return isIdentity(key) || isEmptyMetadata(key, item)
		})
	case []any:
		for _, item := range value {
			removeIdentity(item)
		}
	}
}

func isIdentity(key string) bool {
	return slices.ContainsFunc([]string{"app.kubernetes.io/", "otilm.com/", "helm.sh/", "checksum/"}, func(prefix string) bool {
		return strings.HasPrefix(key, prefix)
	})
}

func isEmptyMetadata(key string, value any) bool {
	entries, ok := value.(map[string]any)
	return ok && len(entries) == 0 && slices.Contains([]string{"labels", "annotations", "matchLabels", "selector"}, key)
}
