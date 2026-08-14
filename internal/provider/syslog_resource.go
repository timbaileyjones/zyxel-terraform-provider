package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/timbaileyjones/terraform-provider-zyxel/internal/zyxelclient"
)

var _ resource.Resource = &SyslogResource{}
var _ resource.ResourceWithConfigure = &SyslogResource{}
var _ resource.ResourceWithImportState = &SyslogResource{}

// SyslogResource manages `syslog` / `syslog server ...` directives.
type SyslogResource struct {
	registry *zyxelclient.Registry
}

// NewSyslogResource is the resource constructor.
func NewSyslogResource() resource.Resource { return &SyslogResource{} }

// Metadata sets the Terraform type name.
func (r *SyslogResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_syslog"
}

type syslogServerModel struct {
	Address types.String `tfsdk:"address"`
	Level   types.Int64  `tfsdk:"level"`
	UDPPort types.Int64  `tfsdk:"udp_port"`
}

type syslogModel struct {
	ID      types.String        `tfsdk:"id"`
	Device  types.String        `tfsdk:"device"`
	Enabled types.Bool          `tfsdk:"enabled"`
	Server  []syslogServerModel `tfsdk:"server"`
}

// Schema defines the resource attributes and blocks.
func (r *SyslogResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages remote syslog (`syslog` / `syslog server <addr> level <0-7>`). Log type/facility filters are not managed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Same as `device`.",
			},
			"device": schema.StringAttribute{
				Required:    true,
				Description: "Name of a `device {}` block configured on the provider.",
			},
			"enabled": schema.BoolAttribute{
				Required:    true,
				Description: "Whether syslog logging is enabled.",
			},
		},
		Blocks: map[string]schema.Block{
			"server": schema.ListNestedBlock{
				Description: "Syslog destinations. Omit to enable logging without a remote server.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"address": schema.StringAttribute{
							Required:    true,
							Description: "IPv4 or IPv6 address of the syslog server.",
						},
						"level": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Description: "Severity 0–7. Defaults to 7.",
						},
						"udp_port": schema.Int64Attribute{
							Optional:    true,
							Description: "UDP port. Omit to use the device default of 514.",
						},
					},
				},
			},
		},
	}
}

// Configure receives the shared *zyxelclient.Registry from the provider.
func (r *SyslogResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	registry, ok := req.ProviderData.(*zyxelclient.Registry)
	if !ok {
		resp.Diagnostics.AddError("Unexpected resource configure type", fmt.Sprintf("Expected *zyxelclient.Registry, got: %T", req.ProviderData))
		return
	}
	r.registry = registry
}

// Create writes the planned configuration to the device.
func (r *SyslogResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan syslogModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.applyAndRead(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read refreshes state from the device.
func (r *SyslogResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state syslogModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := r.registry.Get(state.Device.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unknown device", err.Error())
		return
	}
	config, err := client.GetConfig()
	if err != nil {
		resp.Diagnostics.AddError("Failed to read switch configuration", err.Error())
		return
	}
	got := zyxelclient.GetSyslog(config)
	if !got.Enabled && len(got.Servers) == 0 {
		resp.State.RemoveResource(ctx)
		return
	}
	fromSyslogConfig(&state, got)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the planned configuration to the device.
func (r *SyslogResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan syslogModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.applyAndRead(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete removes this resource's directives from the device.
func (r *SyslogResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state syslogModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := r.registry.Get(state.Device.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unknown device", err.Error())
		return
	}
	_, err = client.UpdateConfig(func(config []byte) ([]byte, error) {
		return zyxelclient.RemoveSyslog(config), nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to write switch configuration", err.Error())
	}
}

// ImportState treats the import ID as documented on the resource.
func (r *SyslogResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("device"), req, resp)
}

func (r *SyslogResource) applyAndRead(_ context.Context, plan *syslogModel, diags *diag.Diagnostics) {
	cfg := zyxelclient.SyslogConfig{Enabled: plan.Enabled.ValueBool()}
	for _, s := range plan.Server {
		srv := zyxelclient.SyslogServer{Address: s.Address.ValueString(), Level: 7}
		if !s.Level.IsNull() && !s.Level.IsUnknown() {
			srv.Level = int(s.Level.ValueInt64())
		}
		if srv.Level < 0 || srv.Level > 7 {
			diags.AddAttributeError(path.Root("server"), "Invalid syslog level", "level must be 0–7.")
			return
		}
		if !s.UDPPort.IsNull() && !s.UDPPort.IsUnknown() {
			srv.Port = int(s.UDPPort.ValueInt64())
		}
		cfg.Servers = append(cfg.Servers, srv)
	}
	client, err := r.registry.Get(plan.Device.ValueString())
	if err != nil {
		diags.AddError("Unknown device", err.Error())
		return
	}
	confirmed, err := client.UpdateConfig(func(config []byte) ([]byte, error) {
		return zyxelclient.SetSyslog(config, cfg), nil
	})
	if err != nil {
		diags.AddError("Failed to write switch configuration", err.Error())
		return
	}
	plan.ID = plan.Device
	fromSyslogConfig(plan, zyxelclient.GetSyslog(confirmed))
}

func fromSyslogConfig(model *syslogModel, cfg zyxelclient.SyslogConfig) {
	model.Enabled = types.BoolValue(cfg.Enabled)
	model.Server = make([]syslogServerModel, 0, len(cfg.Servers))
	for _, srv := range cfg.Servers {
		m := syslogServerModel{
			Address: types.StringValue(srv.Address),
			Level:   types.Int64Value(int64(srv.Level)),
		}
		if srv.Port != 0 && srv.Port != 514 {
			m.UDPPort = types.Int64Value(int64(srv.Port))
		}
		model.Server = append(model.Server, m)
	}
}
