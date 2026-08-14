// F0 CoreML selection oracle: load a compiled linear model, construct a typed
// MLMultiArray input, predict, read the typed output, and let every owned
// value close deterministically (ARC scope teardown at program end).
//
// This file is the baseline Swift program for scenario ML-F0-1 in
// docs/specs/f0-apple-selection-2026-08-14.md. It is a development oracle:
// it proves ABI behavior and is never linked, loaded, embedded, or copied
// into a production consumer.
//
// Usage: f0_coremml_oracle <model.mlmodelc>
//
// The model is compiled from swiftgen/testdata/f0/f0-linear.mlmodel by
//
//   xcrun coremlcompiler compile f0-linear.mlmodel -o f0-linear.mlmodelc
//
// The compiled model computes y = 2*x0 + 3*x1 - x2 + 5 from a three-element
// input; every printed value is pinned by the F0 selection manifest.
import CoreML
import Foundation

guard CommandLine.arguments.count == 2 else {
    fputs("usage: f0_coremml_oracle <model.mlmodelc>\n", stderr)
    exit(2)
}

// Class-heavy path: MLModelConfiguration, MLModel load.
let config = MLModelConfiguration()
config.computeUnits = .cpuOnly // pin determinism: no GPU scheduling variance
let model = try MLModel(contentsOf: URL(fileURLWithPath: CommandLine.arguments[1]), configuration: config)
print("model.description=\(model.modelDescription.description)")

// Construct a typed input: MLMultiArray of shape [3], Float32 scalars.
let input = try MLMultiArray(shape: [3], dataType: .float)
input[0] = NSNumber(value: 1.5)
input[1] = NSNumber(value: -2.25)
input[2] = NSNumber(value: 4.0)

let provider = try MLDictionaryFeatureProvider(dictionary: ["input": input])
print("input.shape=\(input.shape.map { $0.intValue })")
print("input.scalars=\(String(format: "%.6f %.6f %.6f", input[0].floatValue, input[1].floatValue, input[2].floatValue))")

// Predict and read typed output: model y = 2*x0 + 3*x1 - x2 + 5.
let prediction = try model.prediction(from: provider)
guard let out = prediction.featureValue(for: "output")?.multiArrayValue else {
    fputs("no multiarray output named output\n", stderr)
    exit(3)
}
print("output.shape=\(out.shape.map { $0.intValue })")
print("output.scalar=\(String(format: "%.6f", out[0].floatValue))")

// Second prediction on a second typed input exercises reuse of the model and
// a second owned input/provider/prediction cycle.
let input2 = try MLMultiArray(shape: [3], dataType: .float)
input2[0] = NSNumber(value: 0.0)
input2[1] = NSNumber(value: 0.0)
input2[2] = NSNumber(value: 0.0)
let provider2 = try MLDictionaryFeatureProvider(dictionary: ["input": input2])
let prediction2 = try model.prediction(from: provider2)
let out2 = prediction2.featureValue(for: "output")!.multiArrayValue!
print("output.zero=\(String(format: "%.6f", out2[0].floatValue))")

// Model description names the typed contract the scenario reads back.
print("inputName=\(model.modelDescription.inputDescriptionsByName.keys.sorted().joined(separator: ","))")
print("outputName=\(model.modelDescription.outputDescriptionsByName.keys.sorted().joined(separator: ","))")
