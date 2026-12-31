package codegen

// ReactActionsPreset binds native React and Radix actions to public RPCs.
const ReactActionsPreset = "react-actions"

const reactActionsSchema = `
type: object
additionalProperties: false
required: [buttons, menu]
$defs:
  id: {type: string, pattern: "^[A-Za-z][A-Za-z0-9]*$"}
  text: {type: string, minLength: 1}
properties:
  buttons:
    type: object
    minProperties: 1
    propertyNames: {allOf: [{$ref: "#/$defs/id"}, {not: {const: item}}]}
    additionalProperties: {type: string}
  menu: {$ref: "#/$defs/text"}
  guarded:
    type: object
    propertyNames: {$ref: "#/$defs/id"}
    additionalProperties:
      type: object
      required: [method, label, as]
      additionalProperties: false
      properties:
        method: {$ref: "#/$defs/text"}
        label: {$ref: "#/$defs/text"}
        as: {$ref: "#/$defs/id"}
`

// ESMethod resolves the SDK property for a method descriptor.
func ESMethod(name string) string { return ESProperty(lowerFirst(name)) }

// ESProperty escapes names reserved by Protobuf-ES.
func ESProperty(prop string) string {
	switch prop {
	case "constructor", "toString", "toJSON", "valueOf":
		return prop + "$"
	}
	return prop
}
