import CoreML
import Foundation

private var serviceDeinits = 0

public class CoreMLLinearService {
	private var model: MLModel?

	public init() {}

	deinit {
		serviceDeinits += 1
	}

	// loadModel loads a compiled .mlmodelc bundle from path.
	// Returns 0 on success, or -1 on failure.
	public func loadModel(_ path: String) -> Int {
		let config = MLModelConfiguration()
		config.computeUnits = .cpuOnly
		do {
			let url = URL(fileURLWithPath: path)
			let m = try MLModel(contentsOf: url, configuration: config)
			self.model = m
			return 0
		} catch {
			self.model = nil
			return -1
		}
	}

	// isLoaded reports whether a model is loaded.
	public func isLoaded() -> Bool {
		return model != nil
	}

	// noop is a no-op control method.
	public func noop() -> Int {
		return 0
	}

	// predict3 runs synchronous CoreML linear inference with [x0, x1, x2].
	// The loaded model computes y = 2*x0 + 3*x1 - x2 + 5.
	// Returns the output scalar, or Double.nan on failure.
	public func predict3(_ x0: Double, _ x1: Double, _ x2: Double) -> Double {
		guard let model = self.model else {
			return Double.nan
		}
		do {
			let input = try MLMultiArray(shape: [3], dataType: .float)
			input[0] = NSNumber(value: Float(x0))
			input[1] = NSNumber(value: Float(x1))
			input[2] = NSNumber(value: Float(x2))

			let provider = try MLDictionaryFeatureProvider(dictionary: ["input": input])
			let prediction = try model.prediction(from: provider)
			guard let out = prediction.featureValue(for: "output")?.multiArrayValue else {
				return Double.nan
			}
			return Double(out[0].floatValue)
		} catch {
			return Double.nan
		}
	}
}

// coremlServiceDeinitCount returns the count of CoreMLLinearService instances deallocated.
public func coremlServiceDeinitCount() -> Int {
	return serviceDeinits
}
