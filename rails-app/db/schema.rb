# This file is auto-generated from the current state of the database. Instead
# of editing this file, please use the migrations feature of Active Record to
# incrementally modify your database, and then regenerate this schema definition.
#
# This file is the source Rails uses to define your schema when running `bin/rails
# db:schema:load`. When creating a new database, `bin/rails db:schema:load` tends to
# be faster and is potentially less error prone than running all of your
# migrations from scratch. Old migrations may fail to apply correctly if those
# migrations use external dependencies or application code.
#
# It's strongly recommended that you check this file into your version control system.

ActiveRecord::Schema[7.1].define(version: 2024_03_05_152048) do
  # These are extensions that must be enabled in order to support this database
  enable_extension "plpgsql"

  create_table "buyers", force: :cascade do |t|
    t.bigint "deal_id", null: false
    t.string "kind", default: "individual", null: false
    t.string "full_name", null: false
    t.string "street"
    t.string "city"
    t.string "county"
    t.string "postal_code"
    t.string "residence_jurisdiction", limit: 2
    t.boolean "has_prior_plate", default: false, null: false
    t.string "driver_licence_number"
    t.datetime "created_at", precision: nil, null: false
    t.datetime "updated_at", precision: nil, null: false
    t.index ["deal_id"], name: "index_buyers_on_deal_id", unique: true
  end

  create_table "co_owners", force: :cascade do |t|
    t.bigint "deal_id", null: false
    t.string "full_name", null: false
    t.string "driver_licence_number"
    t.integer "position", default: 1, null: false
    t.datetime "created_at", null: false
    t.datetime "updated_at", null: false
    t.index ["deal_id"], name: "index_co_owners_on_deal_id"
  end

  create_table "dealer_regions", force: :cascade do |t|
    t.string "code", null: false
    t.string "name", null: false
    t.datetime "created_at", precision: nil, null: false
    t.datetime "updated_at", precision: nil, null: false
    t.index ["code"], name: "index_dealer_regions_on_code", unique: true
  end

  create_table "deals", force: :cascade do |t|
    t.bigint "dealer_region_id", null: false
    t.string "deal_number", null: false
    t.string "vin", null: false
    t.string "model", null: false
    t.boolean "new_vehicle", default: true, null: false
    t.bigint "price_cents", null: false
    t.datetime "delivered_at", precision: nil, null: false
    t.string "jurisdiction_code", limit: 2, null: false
    t.string "status", default: "delivered", null: false
    t.datetime "created_at", precision: nil, null: false
    t.datetime "updated_at", precision: nil, null: false
    t.string "lessor_name"
    t.string "lienholder_name"
    t.string "lienholder_elt_id"
    t.bigint "trade_in_cents"
    t.integer "curb_weight_kg"
    t.index ["deal_number"], name: "index_deals_on_deal_number", unique: true
    t.index ["dealer_region_id"], name: "index_deals_on_dealer_region_id"
    t.index ["vin"], name: "index_deals_on_vin"
  end

  create_table "registration_packets", force: :cascade do |t|
    t.bigint "deal_id", null: false
    t.string "jurisdiction", null: false
    t.string "currency", default: "USD", null: false
    t.jsonb "fee_lines", default: [], null: false
    t.bigint "total_cents", default: 0, null: false
    t.jsonb "documents", default: [], null: false
    t.jsonb "temp_tag", default: {}, null: false
    t.jsonb "title", default: {}, null: false
    t.jsonb "lien_filing", default: {}, null: false
    t.date "submission_due_on"
    t.jsonb "warnings", default: [], null: false
    t.jsonb "rejections", default: [], null: false
    t.datetime "prepared_at", precision: nil
    t.datetime "created_at", null: false
    t.datetime "updated_at", null: false
    t.index ["deal_id"], name: "index_registration_packets_on_deal_id", unique: true
  end

  create_table "submissions", force: :cascade do |t|
    t.bigint "deal_id", null: false
    t.string "kind", null: false
    t.string "service", null: false
    t.string "path", null: false
    t.string "idempotency_key", null: false
    t.jsonb "payload", default: {}, null: false
    t.string "status", default: "pending", null: false
    t.jsonb "response_body"
    t.integer "response_status"
    t.datetime "sent_at", precision: nil
    t.datetime "created_at", null: false
    t.datetime "updated_at", null: false
    t.index ["deal_id", "kind"], name: "index_submissions_on_deal_id_and_kind"
    t.index ["deal_id"], name: "index_submissions_on_deal_id"
    t.index ["idempotency_key"], name: "index_submissions_on_idempotency_key"
  end

  create_table "temp_tags", force: :cascade do |t|
    t.bigint "deal_id", null: false
    t.string "tag_number"
    t.date "issued_on", null: false
    t.date "expires_on", null: false
    t.string "reason", default: "delivery", null: false
    t.datetime "created_at", null: false
    t.datetime "updated_at", null: false
    t.index ["deal_id"], name: "index_temp_tags_on_deal_id"
  end

  create_table "users", force: :cascade do |t|
    t.bigint "dealer_region_id", null: false
    t.string "email", null: false
    t.string "name"
    t.string "api_token", null: false
    t.string "role", default: "dealer_staff", null: false
    t.datetime "created_at", precision: nil, null: false
    t.datetime "updated_at", precision: nil, null: false
    t.index ["api_token"], name: "index_users_on_api_token", unique: true
    t.index ["dealer_region_id"], name: "index_users_on_dealer_region_id"
    t.index ["email"], name: "index_users_on_email", unique: true
  end

  add_foreign_key "buyers", "deals"
  add_foreign_key "co_owners", "deals"
  add_foreign_key "deals", "dealer_regions"
  add_foreign_key "registration_packets", "deals"
  add_foreign_key "submissions", "deals"
  add_foreign_key "temp_tags", "deals"
  add_foreign_key "users", "dealer_regions"
end
