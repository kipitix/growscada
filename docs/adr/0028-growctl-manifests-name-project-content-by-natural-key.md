# Growctl manifests name a Project's content by its natural keys

A manifest is written by an Engineer and read strictly (ADR 0005), so it names
what it declares the way people name it, never by the UUID the server happens
to have generated: a Tag by its name (ADR 0003), a Device or an Environment by
its name — unique in its Project — and a reference between them by that name
too (`Tag.spec.supplier`, the keys of `Environment.spec.devices`). The UUID
remains the internal identity of the REST paths; growctl resolves a name against
the server's current state together with the Devices and Tags the same manifest
declares, and rejects the whole plan before the first change when a reference of
an object the plan keeps points to nothing, or to an object the same plan
removes. References between objects that disappear together are pruned in the
reverse order of their dependencies. This keeps a manifest
readable and portable between a development and a plant server, whose rows never
share UUIDs.

The same rule says what an absent field means. A map of references that is
absent is unmanaged (`Environment.spec.devices`), while an empty map declares
that the Environment holds no Device; a tri-state scalar added to an old kind
(`Tag.spec.description`, `Tag.spec.supplier`) distinguishes "leave the server's
value alone" from an explicit empty value, so a manifest written before the field
existed keeps working. `growctl get -o yaml` prints the full desired state, with
those fields explicit, so its output can be applied again as is. Deletion never
follows a reference silently: `delete -f` removes only what the manifest names
(a Project or Library still goes with all its content, as before), and `--prune`
removes the pairs of an Environment it deletes because the pair cannot stand
without its Environment — never a Tag's supplier or a pair just to make a Device
removable.

A protocol configuration names the work a Device Gateway executes, so the same
plan check rejects a `simulation` config entry whose surviving Tag is not
supplied by that Device in the desired state: the server would accept the
configuration, but the Gateway could only be refused at every write. This is a
manifest-integrity check, not a new server invariant.

## Considered Options

- **UUIDs in manifests**: rejected. A manifest would depend on one server's
  generated rows and stop being the readable, portable declaration of a
  configuration; names are already unique natural keys of the domain.
- **A separate `EnvironmentDevice` manifest kind**: rejected. A pair is not
  content an Engineer names on its own; it belongs to the Environment whose map
  declares it, and a map key makes a duplicate impossible.
- **Patch-style omitted fields everywhere**: rejected for new root kinds, and
  kept only where an old manifest must keep working: absent `comment` or
  `config` is the empty value, while an absent reference map leaves the pairs
  unmanaged.
- **Cascading deletion by references**: rejected. The server refuses to delete a
  referenced Device or an Environment with pairs (ADR 0008's "references are
  refused, never cascaded"), and growctl does not hide that refusal by quietly
  rewriting the Draft.
