package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/updatecli/updatecli/pkg/core/cmdoptions"
	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/core/telemetry"
	"github.com/updatecli/updatecli/pkg/core/tmp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Prepare runs all preparation phases under the provided context,
// emitting an OTel span for the overall prepare phase and one child span per sub-phase.
func (e *Engine) Prepare(ctx context.Context) (err error) {
	log.Title("Prepare")

	tracer := e.tracer
	ctx, span := tracer.Start(ctx, "updatecli.prepare")
	defer span.End()

	var defaultCrawlersEnabled bool

	e.gateVulnerabilityScan()

	err = tmp.Create()
	if err != nil {
		telemetry.RecordSpanError(span, err)
		return err
	}

	{
		_, loadSpan := tracer.Start(ctx, "updatecli.load_configurations")
		err = e.LoadConfigurations()
		if !errors.Is(err, ErrNoManifestDetected) && err != nil {
			log.Errorln(err)
			log.Infof("\n%d pipeline(s) successfully loaded\n", len(e.Pipelines))
			telemetry.RecordSpanError(loadSpan, err)
		}
		if errors.Is(err, ErrNoManifestDetected) {
			defaultCrawlersEnabled = true
		}
		loadSpan.SetAttributes(attribute.Int("updatecli.pipelines_loaded", len(e.Pipelines)))
		loadSpan.End()
	}

	// Checked before any clone, so a run from the wrong directory fails fast. Autodiscovery
	// copies the scms of the manifests loaded here into the pipelines it generates.
	if err = e.checkLocalCheckout(); err != nil {
		telemetry.RecordSpanError(span, err)
		return err
	}

	// SCM initialization must happen before autodiscovery so that git repository
	// directories are available for crawlers to analyze.
	{
		_, scmSpan := tracer.Start(ctx, "updatecli.init_scm")
		err = e.InitSCM()
		if err != nil {
			telemetry.RecordSpanError(scmSpan, err)
			scmSpan.End()
			telemetry.RecordSpanError(span, err)
			return err
		}
		scmSpan.End()
	}

	{
		_, adSpan := tracer.Start(ctx, "updatecli.autodiscovery",
			trace.WithAttributes(
				attribute.Bool("updatecli.autodiscovery.default_crawlers_enabled", defaultCrawlersEnabled),
			),
		)
		err = e.LoadAutoDiscovery(ctx, defaultCrawlersEnabled)
		if err != nil {
			telemetry.RecordSpanError(adSpan, err)
			adSpan.End()
			telemetry.RecordSpanError(span, err)
			return err
		}
		adSpan.End()
	}

	{
		_, orderSpan := tracer.Start(ctx, "updatecli.order_pipelines")
		err = e.OrderPipelines()
		if err != nil {
			telemetry.RecordSpanError(orderSpan, err)
			orderSpan.End()
			telemetry.RecordSpanError(span, err)
			return err
		}
		orderSpan.End()
	}

	if len(e.Pipelines) == 0 {
		err = fmt.Errorf("no valid pipeline found")
		telemetry.RecordSpanError(span, err)
		return err
	}

	return nil
}

// gateVulnerabilityScan turns the vulnerability scan off unless experimental
// features are enabled. It runs before any pipeline copies the options.
func (e *Engine) gateVulnerabilityScan() {
	if !e.Options.Pipeline.VulnerabilityScan || cmdoptions.Experimental {
		return
	}
	log.Warningf("The vulnerability scan requires the flag --experimental, skipping it.")
	e.Options.Pipeline.VulnerabilityScan = false
}
