// The test renders each case twice: as the spec of a Connector with the builders of the operator, and as the
// values of the test chart with Helm. It is in package connector because the builders are internal to the
// operator; run.sh copies it into a checkout.
package connector

import (
	"bytes"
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
		if object.Spec.Strategy.Type == "" {
			quarter := intstr.FromString("25%")
			object.Spec.Strategy = appsv1.DeploymentStrategy{
				Type:          appsv1.RollingUpdateDeploymentStrategyType,
				RollingUpdate: &appsv1.RollingUpdateDeployment{MaxSurge: &quarter, MaxUnavailable: &quarter},
			}
		}
		connector := &object.Spec.Template.Spec.Containers[0]
		connector.Name = chartName
		// The chart does not add the additional ports to the container.
		connector.Ports = connector.Ports[:1]
		// The API server sets these defaults when one of the two leaves them out.
		connector.Ports[0].Protocol = corev1.ProtocolTCP
		for _, variable := range connector.Env {
			if variable.ValueFrom != nil && variable.ValueFrom.FieldRef != nil {
				variable.ValueFrom.FieldRef.APIVersion = "v1"
			}
		}
		pod := &object.Spec.Template.Spec
		for _, container := range slices.Concat(pod.Containers, pod.InitContainers) {
			if container.SecurityContext != nil && container.SecurityContext.Privileged == nil {
				container.SecurityContext.Privileged = new(false)
			}
		}
	case *networkingv1.NetworkPolicy:
		// The operator refers to an additional port by the name it has in the container.
		for _, rule := range object.Spec.Ingress {
			for i := range rule.Ports {
				for _, port := range conn.Spec.AdditionalPorts {
					if rule.Ports[i].Port.StrVal == port.Name {
						rule.Ports[i].Port = new(intstr.FromInt32(port.Port))
					}
				}
			}
		}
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
	return withoutIdentity(plain).(map[string]any)
}

// withoutIdentity removes the labels and annotations that name the installer, and the maps left empty by that.
func withoutIdentity(value any) any {
	switch value := value.(type) {
	case map[string]any:
		for key, item := range value {
			for _, prefix := range []string{"app.kubernetes.io/", "otilm.com/", "helm.sh/", "checksum/"} {
				if strings.HasPrefix(key, prefix) {
					delete(value, key)
				}
			}
			item = withoutIdentity(item)
			if labels, ok := item.(map[string]any); ok && len(labels) == 0 && (key == "labels" || key == "annotations" || key == "matchLabels" || key == "selector") {
				delete(value, key)
			} else if _, ok := value[key]; ok {
				value[key] = item
			}
		}
	case []any:
		for i := range value {
			value[i] = withoutIdentity(value[i])
		}
	}
	return value
}
