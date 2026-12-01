package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/restmapper"
	"k8s.io/client-go/tools/clientcmd"
)

// stringList is a flag.Value that accepts repeated and/or comma-separated values.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*s = append(*s, part)
		}
	}
	return nil
}

func main() {
	var resources stringList
	apply := flag.Bool("apply", false, "Delete the resources. Without it, only print what would be deleted (dry run)")
	namespace := flag.String("namespace", "", "Namespace (workspace) to clean up (required)")
	kubeconfig := flag.String("kubeconfig", "", "Path to kubeconfig (default: $KUBECONFIG or ~/.kube/config)")
	kubeContext := flag.String("context", "", "Kubeconfig context to use (default: current context)")
	flag.Var(&resources, "resource", "Resource kind to delete, e.g. deployments,svc,configmaps. Repeatable or comma-separated (required)")
	flag.Parse()

	if *namespace == "" || len(resources) == 0 {
		fmt.Fprintln(os.Stderr, "Both -namespace and -resource are required")
		flag.Usage()
		os.Exit(2)
	}

	if err := run(*kubeconfig, *kubeContext, *namespace, resources, *apply); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(kubeconfig, kubeContext, namespace string, resources []string, apply bool) error {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfig != "" {
		rules.ExplicitPath = kubeconfig
	}
	overrides := &clientcmd.ConfigOverrides{CurrentContext: kubeContext}
	clientConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides)

	restConfig, err := clientConfig.ClientConfig()
	if err != nil {
		return fmt.Errorf("loading kubeconfig: %w", err)
	}
	rawConfig, err := clientConfig.RawConfig()
	if err != nil {
		return fmt.Errorf("reading kubeconfig: %w", err)
	}
	ctxName := rawConfig.CurrentContext
	if kubeContext != "" {
		ctxName = kubeContext
	}

	dyn, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return fmt.Errorf("creating dynamic client: %w", err)
	}
	disc, err := discovery.NewDiscoveryClientForConfig(restConfig)
	if err != nil {
		return fmt.Errorf("creating discovery client: %w", err)
	}
	mapper := restmapper.NewShortcutExpander(
		restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(disc)), disc, nil)

	mode := "DRY RUN"
	if apply {
		mode = "APPLY"
	}
	fmt.Printf("[%s] context=%s namespace=%s resources=%v\n", mode, ctxName, namespace, resources)

	ctx := context.Background()
	var failed, total int
	for _, name := range resources {
		gvr, err := resolve(mapper, name)
		if err != nil {
			fmt.Printf("Skipping %q: %v\n", name, err)
			failed++
			continue
		}

		list, err := dyn.Resource(gvr).Namespace(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			fmt.Printf("Error listing %s: %v\n", gvr.GroupResource(), err)
			failed++
			continue
		}
		if len(list.Items) == 0 {
			fmt.Printf("%s: nothing found\n", gvr.GroupResource())
			continue
		}

		for _, item := range list.Items {
			total++
			ref := fmt.Sprintf("%s/%s", gvr.GroupResource(), item.GetName())
			if !apply {
				fmt.Println("Would delete:", ref)
				continue
			}
			fmt.Println("Deleting:", ref)
			if err := dyn.Resource(gvr).Namespace(namespace).Delete(ctx, item.GetName(), metav1.DeleteOptions{}); err != nil {
				fmt.Printf("Error deleting %s: %v\n", ref, err)
				failed++
			}
		}
	}

	verb := "would be deleted"
	if apply {
		verb = "processed"
	}
	fmt.Printf("Done: %d resource(s) %s, %d error(s)\n", total, verb, failed)
	if !apply {
		fmt.Println("Dry run only. Re-run with -apply to delete.")
	}
	if failed > 0 {
		return fmt.Errorf("%d error(s) occurred", failed)
	}
	return nil
}

// resolve turns a user-supplied name (plural, singular, kind or short name) into a
// namespaced GroupVersionResource.
func resolve(mapper meta.RESTMapper, name string) (schema.GroupVersionResource, error) {
	gvr, err := mapper.ResourceFor(schema.ParseGroupResource(name).WithVersion(""))
	if err != nil {
		return schema.GroupVersionResource{}, fmt.Errorf("unknown resource type: %w", err)
	}
	gvk, err := mapper.KindFor(gvr)
	if err != nil {
		return schema.GroupVersionResource{}, err
	}
	mapping, err := mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
	if err != nil {
		return schema.GroupVersionResource{}, err
	}
	if mapping.Scope.Name() != meta.RESTScopeNameNamespace {
		return schema.GroupVersionResource{}, fmt.Errorf("%s is cluster-scoped, only namespaced resources are supported", gvr.GroupResource())
	}
	return gvr, nil
}
