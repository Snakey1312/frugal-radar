'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { loadSeedMatches, buildShippingProfile, buildPaymentProfile } = require('../lib/search-pipeline');
const { calculateOfferCosts } = require('../public/cost-calculator');

test('eMAG seed snapshot rows are first-party so the Genius toggle affects shipping', () => {
  const seeds = loadSeedMatches();
  assert.ok(seeds.length > 0, 'expected dated eMAG snapshot rows');

  for (const seed of seeds) {
    assert.equal(seed.storeId, 'emag');
    assert.equal(seed.marketplace.sellerType, '1p');
    assert.equal(seed.marketplace.isGeniusEligible, true);
    assert.equal(seed.priceNote.startsWith('preț eMAG din '), true);
  }

  const { stores } = require('../data/stores.json');
  const emag = stores.find((s) => s.id === 'emag');
  const offer = {
    ...seeds[0],
    rawPrice: seeds[0].price,
    shippingProfile: buildShippingProfile(emag),
    paymentProfile: buildPaymentProfile(emag),
  };

  const withoutGenius = calculateOfferCosts(offer, { deliveryType: 'easybox', memberships: { emagGenius: 'none' } });
  const withGenius = calculateOfferCosts(offer, { deliveryType: 'easybox', memberships: { emagGenius: 'light' } });

  assert.ok(offer.rawPrice >= 30, 'seed offer should clear the Genius Light locker threshold');
  assert.equal(withoutGenius.shippingFee, 14.99);
  assert.equal(withoutGenius.is3PWarning, false);
  assert.equal(withGenius.shippingFee, 0);
  assert.equal(withGenius.shippingReason, 'Gratuit cu eMAG Genius');
});
