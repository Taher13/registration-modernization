class CreateBuyers < ActiveRecord::Migration[5.2]
  def change
    create_table :buyers do |t|
      t.references :deal, null: false, foreign_key: true, index: { unique: true }
      t.string :kind, null: false, default: "individual"
      t.string :full_name, null: false
      t.string :street
      t.string :city
      t.string :county
      t.string :postal_code
      t.string :residence_jurisdiction, limit: 2
      t.boolean :has_prior_plate, null: false, default: false
      t.string :driver_licence_number
      t.timestamps
    end
  end
end
