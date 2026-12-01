import test from 'node:test'
import assert from 'node:assert/strict'
import { imageDismissIntent, imagePan, imageZoom, shouldDismissImage } from '../src/imagePreviewGesture.ts'

test('only a deliberate one-finger downward swipe starts dismissing an image', () => {
  assert.equal(imageDismissIntent({ dx: 3, dy: 30, numberActiveTouches: 1 }), 'drag')
  assert.equal(imageDismissIntent({ dx: 1, dy: 5, numberActiveTouches: 1 }), 'wait')
  assert.equal(imageDismissIntent({ dx: 50, dy: 5, numberActiveTouches: 1 }), 'ignore')
  assert.equal(imageDismissIntent({ dx: 5, dy: -30, numberActiveTouches: 1 }), 'ignore')
  assert.equal(imageDismissIntent({ dx: 3, dy: 30, numberActiveTouches: 2 }), 'ignore')
})

test('a short drag returns, a long drag or deliberate flick dismisses', () => {
  assert.equal(shouldDismissImage(50, .1, 844), false)
  assert.equal(shouldDismissImage(150, .1, 844), true)
  assert.equal(shouldDismissImage(60, .8, 844), true)
  assert.equal(shouldDismissImage(15, 1.5, 844), false)
  assert.equal(shouldDismissImage(60, -.8, 844), false)
  assert.equal(shouldDismissImage(80, .1, 400), true)
})

test('pinching is bounded at 70 percent and 4 times the fitted image size', () => {
  assert.equal(imageZoom(.1), .7)
  assert.equal(imageZoom(8), 4)
  assert.equal(imageZoom(2.5), 2.5)
})

test('panning keeps the enlarged image covering the viewport and centers smaller dimensions', () => {
  const image = { width: 366, height: 366 }, viewport = { width: 390, height: 844 }
  assert.deepEqual(imagePan(300, 300, 2, image, viewport), { x: 171, y: 0 })
  assert.deepEqual(imagePan(-600, -600, 4, image, viewport), { x: -537, y: -310 })
  assert.deepEqual(imagePan(50, -50, .7, image, viewport), { x: 0, y: 0 })
})
